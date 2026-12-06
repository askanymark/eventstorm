terraform {
  required_version = ">= 1.8, < 2.0"
  required_providers {
    civo = {
      source  = "civo/civo"
      version = "1.3.2"
    }
  }
}

provider "civo" {
  region = var.region
}

resource "civo_network" "eventstorm" {
  label = "eventstorm-civo-dev"
}

resource "civo_firewall" "eventstorm" {
  name                 = "eventstorm-civo-dev"
  network_id           = civo_network.eventstorm.id
  create_default_rules = false

  ingress_rule {
    label      = "kubernetes-api"
    action     = "allow"
    protocol   = "tcp"
    port_range = "6443"
    cidr       = var.admin_cidrs
  }
}

resource "civo_kubernetes_cluster" "eventstorm" {
  name               = "eventstorm-civo-dev"
  network_id         = civo_network.eventstorm.id
  firewall_id        = civo_firewall.eventstorm.id
  cni                = "cilium"
  applications       = "-traefik2-nodeport"
  kubernetes_version = var.kubernetes_version
  write_kubeconfig   = false

  pools {
    label               = "eventstorm"
    size                = var.node_size
    node_count          = var.node_count
    public_ip_node_pool = false
  }
}

output "cluster_name" {
  value = civo_kubernetes_cluster.eventstorm.name
}

output "cluster_id" {
  value = civo_kubernetes_cluster.eventstorm.id
}
