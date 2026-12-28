variable "aws_access_key" {
  type      = string
  sensitive = true
}

variable "aws_secret_key" {
  type      = string
  sensitive = true
}

variable "region" {
  type        = string
  description = "AWS region for the foundation resources."
  default     = "us-east-1"
}

variable "vpc_name" {
  type        = string
  description = "Name tag of the shared VPC."
  default     = "shared-foundation-vpc"
}

variable "vpc_cidr" {
  type        = string
  description = "IPv4 range of the shared VPC."
  default     = "10.30.0.0/16"
}

variable "cost_center" {
  type        = string
  description = "Cost center tag of the shared VPC."
  default     = "cc-3001"
}
