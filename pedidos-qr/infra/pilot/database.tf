# RDS PostgreSQL privado, cifrado, con copias automáticas.
#
# La contraseña del usuario maestro la crea y guarda RDS en Secrets Manager
# (manage_master_user_password): nunca pasa por Terraform ni por su estado.
# El maestro solo se usa para crear los roles migrator y app_api
# (deploy/scripts/bootstrap-db.sh, equivalente a db/init/00-roles.sh).

resource "aws_db_subnet_group" "main" {
  name       = local.name
  subnet_ids = aws_subnet.private[*].id
}

resource "aws_db_parameter_group" "main" {
  name   = "${local.name}-pg${var.db_engine_version}"
  family = "postgres${var.db_engine_version}"

  # Solo conexiones TLS.
  parameter {
    name  = "rds.force_ssl"
    value = "1"
  }

  # Consultas lentas al log (ms).
  parameter {
    name  = "log_min_duration_statement"
    value = "1000"
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_db_instance" "main" {
  identifier     = local.name
  engine         = "postgres"
  engine_version = var.db_engine_version
  instance_class = var.db_instance_class

  allocated_storage     = var.db_allocated_storage_gb
  max_allocated_storage = var.db_max_storage_gb
  storage_type          = "gp3"
  storage_encrypted     = true

  # Sin base inicial: bootstrap-db.sh crea "pedidos" con dueño migrator.
  username                    = "pgadmin"
  manage_master_user_password = true

  db_subnet_group_name   = aws_db_subnet_group.main.name
  vpc_security_group_ids = [aws_security_group.db.id]
  parameter_group_name   = aws_db_parameter_group.main.name
  publicly_accessible    = false
  multi_az               = false # Piloto. En crecimiento: Multi-AZ.

  backup_retention_period  = var.db_backup_retention_days
  backup_window            = "07:00-07:30" # 2:00-2:30 a. m. en Colombia
  maintenance_window       = "sun:07:30-sun:08:30"
  copy_tags_to_snapshot    = true
  delete_automated_backups = false

  auto_minor_version_upgrade  = true
  allow_major_version_upgrade = false

  deletion_protection       = true
  skip_final_snapshot       = false
  final_snapshot_identifier = "${local.name}-final"

  enabled_cloudwatch_logs_exports = ["postgresql"]
  performance_insights_enabled    = false

  apply_immediately = false

  lifecycle {
    prevent_destroy = true
  }
}
