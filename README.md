# Go Microservice on Azure Kubernetes Service

A small Go HTTP service with the platform around it: Azure infrastructure in Terraform, a Helm chart, an Azure DevOps deployment pipeline and GitHub Actions checks.

![Architecture](docs/img/architecture.svg)

## What is in it

- **Infrastructure:** AKS, Container Registry, private PostgreSQL, VNet with NSGs, Log Analytics
- **Container:** multi-stage build, `scratch` final image, runs as non-root with a read-only filesystem
- **Kubernetes:** Helm chart with liveness and readiness probes, resource limits and rolling updates
- **Checks on every pull request:** Go tests, Trivy image scan, `terraform validate`, `helm lint`

## Status and limits

The code passes the checks above. These checks do not deploy to Azure. The database and Application Insights are provisioned, but the app does not use them yet.

## Setup

See [docs/setup.md](docs/setup.md). Run `terraform destroy` after testing, because the resources cost money.
