variable "region" {
  type        = string
  description = "Approved Civo region."
}

variable "kubernetes_version" {
  type        = string
  description = "Approved K3s version listed by Civo in the selected region."
}

variable "admin_cidrs" {
  type        = set(string)
  description = "Operator source CIDRs for Kubernetes API access."

  validation {
    condition     = length(var.admin_cidrs) > 0 && alltrue([for cidr in var.admin_cidrs : try(cidrnetmask(cidr) != "0.0.0.0", false)])
    error_message = "Provide one or more restricted IPv4 CIDRs for Kubernetes API access."
  }
}

variable "node_size" {
  type        = string
  description = "Approved Civo node SKU."
}

variable "node_count" {
  type        = number
  description = "Approved fixed pool size."

  validation {
    condition     = var.node_count >= 1 && floor(var.node_count) == var.node_count
    error_message = "Node count must be a positive integer."
  }
}
