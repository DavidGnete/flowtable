# PENDIENTE (infra pausada por prioridad del usuario):
#   - .github/workflows/deploy.yml (build+push ECR por OIDC, subir deploy/ a
#     releases/<sha>/deploy.tar.gz, SSM -> remote-deploy.sh, environment con
#     aprobación, acciones fijadas por SHA, chequeo "sin PANEL_DEV_MODE").
#   - docs/OPERACION.md (primer despliegue, volver atrás, restaurar RDS,
#     rotar secretos, pago sin pedido, costo mensual).
#   - Probar en Docker: etapa prod del frontend y el enmascarado del log de Caddy.
#
# Piloto (docs/ARQUITECTURA.md, sección AWS): 1 EC2 con Docker Compose
# (Caddy con TLS, API en Go, Next.js) + RDS PostgreSQL privado + S3/CloudFront
# + Secrets Manager + CloudWatch + ECR + despliegue por GitHub Actions (OIDC).
#
# Nunca se aplica sin aprobación del usuario. Ver docs/OPERACION.md.

data "aws_caller_identity" "current" {}
data "aws_partition" "current" {}

locals {
  name       = "${var.project}-${var.environment}"
  account_id = data.aws_caller_identity.current.account_id
  partition  = data.aws_partition.current.partition
  acme_email = var.acme_email != "" ? var.acme_email : var.alert_email

  tags = {
    Project     = var.project
    Environment = var.environment
    ManagedBy   = "terraform"
  }
}
