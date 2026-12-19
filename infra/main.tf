terraform {
  required_version = ">= 1.8.0"
  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "2.38.0"
    }
  }
}

variable "kubeconfig" {
  type    = string
  default = "~/.kube/config"
}

provider "kubernetes" {
  config_path    = pathexpand(var.kubeconfig)
  config_context = "kind-shiftlog"
}

resource "kubernetes_resource_quota_v1" "budget" {
  metadata {
    name      = "lab-budget"
    namespace = "shiftlog"
  }
  spec {
    hard = {
      pods                   = "10"
      "requests.storage"     = "2Gi"
      persistentvolumeclaims = "2"
    }
  }
}
