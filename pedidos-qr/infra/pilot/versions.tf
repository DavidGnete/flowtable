terraform {
  required_version = ">= 1.10"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }

  # Configuración parcial: los valores reales van en backend.hcl (no se sube).
  #   terraform init -backend-config=backend.hcl
  backend "s3" {
    key          = "pilot/terraform.tfstate"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = var.region

  default_tags {
    tags = local.tags
  }
}

# Las métricas de los chequeos de salud de Route 53 y la facturación solo
# existen en us-east-1: sus alarmas viven allí sea cual sea la región.
provider "aws" {
  alias  = "us_east_1"
  region = "us-east-1"

  default_tags {
    tags = local.tags
  }
}
