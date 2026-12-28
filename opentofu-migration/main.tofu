terraform {
  required_version = ">= 1.6.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  region = "us-east-1"
  access_key = var.aws_access_key
  secret_key = var.aws_secret_key
}

variable "bucket_name" {
  type        = string
  description = "Globally unique S3 bucket name."
}
variable "aws_access_key" {
  type      = string
  sensitive = true
}

variable "aws_secret_key" {
  type      = string
  sensitive = true
}

resource "aws_s3_bucket" "migration" {
  bucket = var.bucket_name

  tags = {
    Name        = var.bucket_name
    Environment = "test"
    ManagedBy   = "opentofu"
  }
}

output "bucket_name" {
  value = aws_s3_bucket.migration.id
}

output "bucket_arn" {
  value = aws_s3_bucket.migration.arn
}

output "bucket_region" {
  value = aws_s3_bucket.migration.region
}
