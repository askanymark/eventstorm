// Package mqttbus manages a single MQTT subscription and acknowledged publications.
package mqttbus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

var ErrDisconnected = errors.New("MQTT session unavailable")

type Client struct {
	Broker       string
	ID           string
	Subscription string
	Logger       *slog.Logger

	mu      sync.RWMutex
	session mqtt.Client
}

func (c *Client) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.session != nil && c.session.IsConnectionOpen()
}

func (c *Client) Publish(ctx context.Context, topic string, qos byte, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.RLock()
	session := c.session
	c.mu.RUnlock()
	if session == nil || !session.IsConnectionOpen() {
		return ErrDisconnected
	}
	return wait(ctx, session.Publish(topic, qos, false, payload))
}

// Run processes inbound messages in order. A failed handler leaves its message
// unacknowledged and reconnects so the broker can redeliver it.
func (c *Client) Run(ctx context.Context, handle func(context.Context, string, []byte) error) {
	for ctx.Err() == nil {
		err := c.runSession(ctx, handle)
		if ctx.Err() != nil {
			return
		}
		c.Logger.Warn("MQTT session interrupted", "client_id", c.ID, "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func (c *Client) runSession(ctx context.Context, handle func(context.Context, string, []byte) error) error {
	inbox := make(chan mqtt.Message, 64)
	interrupt := make(chan error, 1)
	signal := func(err error) {
		select {
		case interrupt <- err:
		default:
		}
	}

	opts := mqtt.NewClientOptions()
	opts.AddBroker(c.Broker).SetClientID(c.ID).SetProtocolVersion(4).
		SetCleanSession(false).SetAutoReconnect(false).SetOrderMatters(true).
		SetAutoAckDisabled(true).SetConnectTimeout(3 * time.Second).SetWriteTimeout(time.Second).
		SetKeepAlive(15 * time.Second).SetPingTimeout(5 * time.Second).
		SetConnectionLostHandler(func(_ mqtt.Client, err error) { signal(err) }).
		SetDefaultPublishHandler(func(_ mqtt.Client, msg mqtt.Message) {
			select {
			case inbox <- msg:
			default:
				signal(errors.New("MQTT inbox full"))
			}
		})
	session := mqtt.NewClient(opts)
	defer func() {
		c.mu.Lock()
		c.session = nil
		c.mu.Unlock()
		session.Disconnect(250)
	}()

	// Let Paho finish the bounded connection attempt before calling Disconnect.
	connection := session.Connect()
	connection.Wait()
	if err := connection.Error(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	setup, cancel := context.WithTimeout(ctx, 3*time.Second)
	subscription := session.Subscribe(c.Subscription, 1, nil).(*mqtt.SubscribeToken)
	err := wait(setup, subscription)
	cancel()
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if subscription.Result()[c.Subscription] != 1 {
		return errors.New("broker did not grant requested subscription QoS")
	}

	c.mu.Lock()
	c.session = session
	c.mu.Unlock()
	c.Logger.Info("MQTT session ready", "client_id", c.ID, "subscription", c.Subscription)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-interrupt:
			return err
		default:
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-interrupt:
			return err
		case msg := <-inbox:
			processing, cancel := context.WithTimeout(ctx, 4*time.Second)
			err := handle(processing, msg.Topic(), msg.Payload())
			cancel()
			if err != nil {
				return fmt.Errorf("handle MQTT message: %w", err)
			}
			msg.Ack()
		}
	}
}

func wait(ctx context.Context, token mqtt.Token) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	}
}
