# EC2 con Docker Compose: Caddy (TLS automático) + API + Next.js.
# Sin SSH ni llave: se administra con SSM (Session Manager y Run Command).

data "aws_ssm_parameter" "al2023_ami" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-${var.instance_arch}"
}

# Disco de datos: sobrevive a reemplazar la instancia. /data/media (fotos) y
# /data/caddy (certificados TLS, para no pedirlos de nuevo a Let's Encrypt).
resource "aws_ebs_volume" "data" {
  availability_zone = aws_subnet.public[0].availability_zone
  size              = var.data_volume_gb
  type              = "gp3"
  encrypted         = true

  tags = {
    Name   = "${local.name}-data"
    Backup = "${local.name}-data"
  }

  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_instance" "app" {
  ami                    = data.aws_ssm_parameter.al2023_ami.value
  instance_type          = var.instance_type
  subnet_id              = aws_subnet.public[0].id
  vpc_security_group_ids = [aws_security_group.app.id]
  iam_instance_profile   = aws_iam_instance_profile.app.name

  # Sin key_name: no hay SSH.
  associate_public_ip_address = true

  metadata_options {
    http_tokens                 = "required" # IMDSv2
    http_put_response_hop_limit = 2          # los contenedores (awslogs) lo necesitan
    http_endpoint               = "enabled"
  }

  root_block_device {
    volume_type           = "gp3"
    volume_size           = var.root_volume_gb
    encrypted             = true
    delete_on_termination = true
  }

  user_data = templatefile("${path.module}/user_data.sh.tftpl", {
    data_volume_id = aws_ebs_volume.data.id
    config_param   = aws_ssm_parameter.app_config.name
    region         = var.region
    media_bucket   = aws_s3_bucket.media.bucket
  })

  monitoring = false # Métricas básicas cada 5 min (gratis).

  tags = { Name = local.name }

  lifecycle {
    # Una AMI nueva o un cambio en user_data no reemplaza la instancia sin querer.
    # Para reemplazarla a propósito: terraform apply -replace=aws_instance.app
    ignore_changes = [ami, user_data]
  }
}

resource "aws_volume_attachment" "data" {
  device_name = "/dev/sdf"
  volume_id   = aws_ebs_volume.data.id
  instance_id = aws_instance.app.id
}

resource "aws_eip" "app" {
  domain   = "vpc"
  instance = aws_instance.app.id
  tags     = { Name = local.name }
}

# Configuración no secreta que lee deploy/scripts/remote-deploy.sh en cada
# despliegue (Parameter Store estándar: sin costo). Los secretos van aparte.
resource "aws_ssm_parameter" "app_config" {
  name        = "/${var.project}/${var.environment}/config"
  description = "Configuracion no secreta del despliegue (formato KEY=valor)"
  type        = "String"
  tier        = "Standard"

  value = join("\n", [
    "AWS_REGION=${var.region}",
    "DOMAIN=${var.domain_name}",
    "ACME_EMAIL=${local.acme_email}",
    "ECR_REGISTRY=${local.account_id}.dkr.ecr.${var.region}.amazonaws.com",
    "API_IMAGE=${aws_ecr_repository.app["api"].repository_url}",
    "WEB_IMAGE=${aws_ecr_repository.app["web"].repository_url}",
    "DB_HOST=${aws_db_instance.main.address}",
    "DB_PORT=${aws_db_instance.main.port}",
    "DB_NAME=pedidos",
    "DB_MASTER_SECRET_ARN=${aws_db_instance.main.master_user_secret[0].secret_arn}",
    "MIGRATOR_SECRET_ARN=${aws_secretsmanager_secret.app["migrator_password"].arn}",
    "APP_API_SECRET_ARN=${aws_secretsmanager_secret.app["app_api_password"].arn}",
    "PAYMENTS_KEY_SECRET_ARN=${aws_secretsmanager_secret.app["payments_master_key"].arn}",
    "LOG_GROUP=${aws_cloudwatch_log_group.app.name}",
    "MEDIA_BUCKET=${aws_s3_bucket.media.bucket}",
    "MEDIA_CDN_URL=https://${aws_cloudfront_distribution.media.domain_name}",
    "ARTIFACTS_BUCKET=${aws_s3_bucket.artifacts.bucket}",
  ])
}

# ---- Instantáneas diarias del disco de datos (7 días) ----

data "aws_iam_policy_document" "dlm_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["dlm.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "dlm" {
  name               = "${local.name}-dlm"
  assume_role_policy = data.aws_iam_policy_document.dlm_assume.json
}

resource "aws_iam_role_policy_attachment" "dlm" {
  role       = aws_iam_role.dlm.name
  policy_arn = "arn:${local.partition}:iam::aws:policy/service-role/AWSDataLifecycleManagerServiceRole"
}

resource "aws_dlm_lifecycle_policy" "data" {
  description        = "${local.name} instantaneas diarias del disco de datos"
  execution_role_arn = aws_iam_role.dlm.arn
  state              = "ENABLED"

  policy_details {
    resource_types = ["VOLUME"]
    target_tags = {
      Backup = "${local.name}-data"
    }

    schedule {
      name = "diaria"
      create_rule {
        interval      = 24
        interval_unit = "HOURS"
        times         = ["08:00"] # 3:00 a. m. en Colombia
      }
      retain_rule {
        count = 7
      }
      copy_tags = true
    }
  }
}
