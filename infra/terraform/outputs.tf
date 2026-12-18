output "load_balancer_dns" { value = aws_lb.this.dns_name }
output "ecr_repositories" { value = { for k, r in aws_ecr_repository.service : k => r.repository_url } }
