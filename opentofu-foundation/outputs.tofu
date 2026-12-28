output "vpc_id" {
  description = "ID of the shared VPC. Consumed by Crossplane."
  value       = aws_vpc.shared.id
}

output "vpc_cidr_block" {
  description = "IPv4 range of the shared VPC."
  value       = aws_vpc.shared.cidr_block
}
