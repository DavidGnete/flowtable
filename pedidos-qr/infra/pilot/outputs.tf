# Ninguna salida contiene secretos.

output "public_ip" {
  description = "IP fija de la app. Si no usas Route 53: registro A de domain_name hacia esta IP."
  value       = aws_eip.app.public_ip
}

output "app_url" {
  value = "https://${var.domain_name}"
}

output "instance_id" {
  description = "Variable de GitHub (environment): EC2_INSTANCE_ID."
  value       = aws_instance.app.id
}

output "github_deploy_role_arn" {
  description = "Variable de GitHub (environment): AWS_DEPLOY_ROLE_ARN."
  value       = aws_iam_role.github_deploy.arn
}

output "aws_region" {
  description = "Variable de GitHub (environment): AWS_REGION."
  value       = var.region
}

output "artifacts_bucket" {
  description = "Variable de GitHub (environment): ARTIFACTS_BUCKET."
  value       = aws_s3_bucket.artifacts.bucket
}

output "ecr_api_repository" {
  description = "Variable de GitHub (environment): ECR_API_REPOSITORY."
  value       = aws_ecr_repository.app["api"].name
}

output "ecr_web_repository" {
  description = "Variable de GitHub (environment): ECR_WEB_REPOSITORY."
  value       = aws_ecr_repository.app["web"].name
}

output "db_endpoint" {
  description = "Host privado de RDS (solo alcanzable desde la EC2)."
  value       = aws_db_instance.main.address
}

output "db_master_secret_arn" {
  description = "Secreto del usuario maestro de RDS (lo administra RDS)."
  value       = aws_db_instance.main.master_user_secret[0].secret_arn
}

output "media_bucket" {
  value = aws_s3_bucket.media.bucket
}

output "media_cdn_domain" {
  description = "CloudFront para imágenes (cuando la API escriba en S3)."
  value       = aws_cloudfront_distribution.media.domain_name
}

output "log_group" {
  value = aws_cloudwatch_log_group.app.name
}
