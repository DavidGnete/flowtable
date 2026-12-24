variable "region" {
  description = <<-EOT
    Región de AWS. us-east-1 por defecto: desde Colombia suele tener igual o
    menor latencia que sa-east-1 (São Paulo) y cuesta ~30-50 % menos.
  EOT
  type        = string
  default     = "us-east-1"
}

variable "project" {
  description = "Prefijo de nombres de recursos."
  type        = string
  default     = "pedidos-qr"
}

variable "environment" {
  description = "Nombre del entorno (también el environment de GitHub)."
  type        = string
  default     = "production"
}

variable "domain_name" {
  description = "Dominio público de la app, p. ej. pedidos.ejemplo.com. Los QR apuntan aquí."
  type        = string

  validation {
    condition     = can(regex("^([a-z0-9-]+\\.)+[a-z]{2,}$", var.domain_name))
    error_message = "domain_name debe ser un nombre de dominio en minúsculas, sin https:// ni /."
  }
}

variable "route53_zone_id" {
  description = "Zona de Route 53 del dominio. Vacío: creas el registro A a mano en tu proveedor de DNS."
  type        = string
  default     = ""
}

variable "alert_email" {
  description = "Correo que recibe alarmas y avisos de presupuesto (hay que confirmar la suscripción)."
  type        = string

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.alert_email))
    error_message = "alert_email no parece un correo."
  }
}

variable "acme_email" {
  description = "Correo para Let's Encrypt (avisos de certificados). Vacío: usa alert_email."
  type        = string
  default     = ""
}

variable "monthly_budget_usd" {
  description = "Presupuesto mensual en USD. Avisa al 80 % real y al 100 % proyectado."
  type        = number
  default     = 50
}

variable "github_repository" {
  description = "Repositorio que despliega, formato dueño/nombre."
  type        = string

  validation {
    condition     = can(regex("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$", var.github_repository))
    error_message = "github_repository debe tener la forma dueño/nombre."
  }
}

variable "create_github_oidc_provider" {
  description = "false si la cuenta ya tiene el proveedor OIDC token.actions.githubusercontent.com."
  type        = bool
  default     = true
}

variable "instance_type" {
  description = <<-EOT
    Tipo de la EC2. t3.small (x86_64, 2 GB) por defecto porque los runners
    estándar de GitHub son x86_64. t4g.small (ARM) cuesta ~20 % menos pero
    exige construir las imágenes para arm64 (instance_arch = "arm64").
  EOT
  type        = string
  default     = "t3.small"
}

variable "instance_arch" {
  description = "Arquitectura de la AMI: x86_64 o arm64. Debe coincidir con instance_type."
  type        = string
  default     = "x86_64"

  validation {
    condition     = contains(["x86_64", "arm64"], var.instance_arch)
    error_message = "instance_arch debe ser x86_64 o arm64."
  }
}

variable "root_volume_gb" {
  description = "Disco del sistema (imágenes de Docker)."
  type        = number
  default     = 20
}

variable "data_volume_gb" {
  description = "Disco de datos persistente: fotos subidas (/data/media) y certificados TLS."
  type        = number
  default     = 10
}

variable "db_instance_class" {
  description = "Clase de RDS. db.t4g.micro alcanza para 1 a 5 locales."
  type        = string
  default     = "db.t4g.micro"
}

variable "db_engine_version" {
  description = "Versión de PostgreSQL en RDS (mayor; RDS elige la menor por defecto)."
  type        = string
  default     = "18"
}

variable "db_allocated_storage_gb" {
  description = "Almacenamiento inicial de RDS (crece solo hasta db_max_storage_gb)."
  type        = number
  default     = 20
}

variable "db_max_storage_gb" {
  description = "Tope del crecimiento automático del almacenamiento de RDS."
  type        = number
  default     = 50
}

variable "db_backup_retention_days" {
  description = "Días de copias automáticas de RDS (restauración a un punto en el tiempo)."
  type        = number
  default     = 7
}

variable "log_retention_days" {
  description = "Días que CloudWatch guarda los logs."
  type        = number
  default     = 30
}

variable "vpc_cidr" {
  description = "Rango de la VPC."
  type        = string
  default     = "10.20.0.0/16"
}
