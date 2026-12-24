# Registro A del dominio hacia la IP fija de la EC2, si el dominio está en
# Route 53. Si no, créalo a mano en tu proveedor (salida public_ip).

resource "aws_route53_record" "app" {
  count = var.route53_zone_id != "" ? 1 : 0

  zone_id = var.route53_zone_id
  name    = var.domain_name
  type    = "A"
  ttl     = 300
  records = [aws_eip.app.public_ip]
}
