# Logs y alarmas mínimas (ARQUITECTURA.md): API caída, 5xx (y 5xx en
# webhooks), pagos aprobados sin pedido en caja, presupuesto superado.
# Las alarmas llegan por correo (SNS); hay que confirmar la suscripción.

resource "aws_cloudwatch_log_group" "app" {
  name              = "/${var.project}/${var.environment}/app"
  retention_in_days = var.log_retention_days
}

resource "aws_sns_topic" "alerts" {
  name = "${local.name}-alerts"
}

resource "aws_sns_topic_subscription" "alerts_email" {
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# Los chequeos de Route 53 publican métricas solo en us-east-1. Si el piloto
# está en otra región se crea un segundo tema allí (otra confirmación de correo).
locals {
  alerts_in_us_east_1 = var.region == "us-east-1"
}

resource "aws_sns_topic" "alerts_us_east_1" {
  count    = local.alerts_in_us_east_1 ? 0 : 1
  provider = aws.us_east_1
  name     = "${local.name}-alerts"
}

resource "aws_sns_topic_subscription" "alerts_us_east_1_email" {
  count     = local.alerts_in_us_east_1 ? 0 : 1
  provider  = aws.us_east_1
  topic_arn = aws_sns_topic.alerts_us_east_1[0].arn
  protocol  = "email"
  endpoint  = var.alert_email
}

locals {
  alerts_topic_us_east_1 = local.alerts_in_us_east_1 ? aws_sns_topic.alerts.arn : aws_sns_topic.alerts_us_east_1[0].arn
  metrics_namespace      = "PedidosQR/${var.environment}"
}

# ---- API caída: chequeo HTTPS desde internet a /api/health ----
# /api/health también comprueba la conexión a la base.

resource "aws_route53_health_check" "api" {
  fqdn              = var.domain_name
  type              = "HTTPS"
  port              = 443
  resource_path     = "/api/health"
  request_interval  = 30
  failure_threshold = 3
  measure_latency   = false

  tags = { Name = "${local.name}-api" }
}

resource "aws_cloudwatch_metric_alarm" "api_down" {
  provider = aws.us_east_1

  alarm_name          = "${local.name}-api-caida"
  alarm_description   = "La API no responde en https://${var.domain_name}/api/health (o no llega a la base). Ver docs/OPERACION.md."
  namespace           = "AWS/Route53"
  metric_name         = "HealthCheckStatus"
  dimensions          = { HealthCheckId = aws_route53_health_check.api.id }
  statistic           = "Minimum"
  period              = 60
  evaluation_periods  = 3
  comparison_operator = "LessThanThreshold"
  threshold           = 1
  treat_missing_data  = "breaching"
  alarm_actions       = [local.alerts_topic_us_east_1]
  ok_actions          = [local.alerts_topic_us_east_1]
}

# ---- 5xx a partir del log de acceso de Caddy (JSON) ----

resource "aws_cloudwatch_log_metric_filter" "http_5xx" {
  name           = "${local.name}-http-5xx"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.logger = \"http.log.access*\" && $.status >= 500 }"

  metric_transformation {
    name          = "Http5xx"
    namespace     = local.metrics_namespace
    value         = "1"
    default_value = "0"
  }
}

resource "aws_cloudwatch_metric_alarm" "http_5xx" {
  alarm_name          = "${local.name}-5xx"
  alarm_description   = "5 o mas respuestas 5xx en 5 minutos."
  namespace           = local.metrics_namespace
  metric_name         = aws_cloudwatch_log_metric_filter.http_5xx.metric_transformation[0].name
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 5
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
  ok_actions          = [aws_sns_topic.alerts.arn]
}

resource "aws_cloudwatch_log_metric_filter" "webhook_5xx" {
  name           = "${local.name}-webhook-5xx"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.logger = \"http.log.access*\" && $.status >= 500 && $.request.uri = \"/api/webhooks*\" }"

  metric_transformation {
    name          = "Webhook5xx"
    namespace     = local.metrics_namespace
    value         = "1"
    default_value = "0"
  }
}

resource "aws_cloudwatch_metric_alarm" "webhook_5xx" {
  alarm_name          = "${local.name}-webhook-5xx"
  alarm_description   = "Un webhook de la pasarela fallo con 5xx: un pago puede no estar llegando a caja. Ver docs/OPERACION.md."
  namespace           = local.metrics_namespace
  metric_name         = aws_cloudwatch_log_metric_filter.webhook_5xx.metric_transformation[0].name
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

# ---- Pago aprobado sin pedido en caja ----
# Contrato con la ola 2 (pagos): la API escribe un log JSON con
# "alert":"payment_without_order" cuando detecta un pago aprobado cuyo pedido
# no pasó a caja (monto distinto, pedido vencido, segundo pago aprobado...).

resource "aws_cloudwatch_log_metric_filter" "payment_without_order" {
  name           = "${local.name}-payment-without-order"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.alert = \"payment_without_order\" }"

  metric_transformation {
    name          = "PaymentWithoutOrder"
    namespace     = local.metrics_namespace
    value         = "1"
    default_value = "0"
  }
}

resource "aws_cloudwatch_metric_alarm" "payment_without_order" {
  alarm_name          = "${local.name}-pago-sin-pedido"
  alarm_description   = "Un pago aprobado no tiene pedido en caja. Revisar YA: docs/OPERACION.md, 'Un cliente pago y el pedido no aparece'."
  namespace           = local.metrics_namespace
  metric_name         = aws_cloudwatch_log_metric_filter.payment_without_order.metric_transformation[0].name
  statistic           = "Sum"
  period              = 60
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

# ---- Instancia y base ----

# Falla de hardware del host: AWS mueve la instancia (mismo disco e IP).
resource "aws_cloudwatch_metric_alarm" "ec2_recover" {
  alarm_name          = "${local.name}-ec2-recuperar"
  alarm_description   = "Fallo el chequeo de sistema de la EC2; se recupera sola."
  namespace           = "AWS/EC2"
  metric_name         = "StatusCheckFailed_System"
  dimensions          = { InstanceId = aws_instance.app.id }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 2
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  alarm_actions       = ["arn:${local.partition}:automate:${var.region}:ec2:recover", aws_sns_topic.alerts.arn]
}

resource "aws_cloudwatch_metric_alarm" "db_storage" {
  alarm_name          = "${local.name}-db-espacio"
  alarm_description   = "RDS con menos de 2 GB libres."
  namespace           = "AWS/RDS"
  metric_name         = "FreeStorageSpace"
  dimensions          = { DBInstanceIdentifier = aws_db_instance.main.identifier }
  statistic           = "Minimum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "LessThanThreshold"
  threshold           = 2 * 1024 * 1024 * 1024
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

resource "aws_cloudwatch_metric_alarm" "db_cpu" {
  alarm_name          = "${local.name}-db-cpu"
  alarm_description   = "RDS por encima de 80 % de CPU durante 15 minutos."
  namespace           = "AWS/RDS"
  metric_name         = "CPUUtilization"
  dimensions          = { DBInstanceIdentifier = aws_db_instance.main.identifier }
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 3
  comparison_operator = "GreaterThanThreshold"
  threshold           = 80
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

# ---- Presupuesto mensual ----

resource "aws_budgets_budget" "monthly" {
  name         = "${local.name}-mensual"
  budget_type  = "COST"
  limit_amount = tostring(var.monthly_budget_usd)
  limit_unit   = "USD"
  time_unit    = "MONTHLY"

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 80
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = [var.alert_email]
  }

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "FORECASTED"
    subscriber_email_addresses = [var.alert_email]
  }
}
