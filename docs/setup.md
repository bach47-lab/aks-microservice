# Microservices Deployment on Azure Kubernetes Service

A Go microservice deployed to AKS using Terraform for infrastructure and Azure DevOps for CI/CD.

## Architecture

```
Internet
    │
    ▼
Azure Load Balancer
    │
    ▼
AKS Cluster  (VNet: 10.1.0.0/16, NSG: allow 80/443)
├── Go HTTP Server  ← Helm release, 2 replicas
│       └── /healthz  /readyz  /
└── App Insights ← telemetry
    │
    ▼ (private VNet: 10.2.0.0/24, NSG: allow 5432 from AKS only)
PostgreSQL Flexible Server

Azure Container Registry  ← Docker images
Azure Monitor / Log Analytics  ← AKS control-plane logs + metrics
```

---

## Prerequisites

Install these on your Fedora machine:

```bash
# Azure CLI
sudo rpm --import https://packages.microsoft.com/keys/microsoft.asc
sudo dnf install -y azure-cli

# Terraform
sudo dnf install -y dnf-plugins-core
sudo dnf config-manager --add-repo https://rpm.releases.hashicorp.com/fedora/hashicorp.repo
sudo dnf install -y terraform

# kubectl
sudo az aks install-cli

# Helm
curl https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# Go (to run the app locally)
sudo dnf install -y golang
```

Verify:
```bash
az --version
terraform --version
kubectl version --client
helm version
go version
```

---

## Step 1 — Clone and configure

```bash
git clone https://github.com/bach47-lab/aks-microservice.git
cd aks-microservice
```

Copy and edit the Terraform variables:

```bash
cp terraform/terraform.tfvars.example terraform/terraform.tfvars
# Edit terraform/terraform.tfvars — change project_name if you want
```

---

## Step 2 — Azure login

```bash
az login
az account show   # confirm the right subscription is selected

# If you have multiple subscriptions:
az account set --subscription "<your-subscription-id>"
```

---

## Step 3 — (Optional) Remote Terraform state

Skip this for a quick test — Terraform will use local state by default.

For proper setup (recommended):

```bash
# Create a storage account for Terraform state
az group create -n rg-tfstate -l francecentral
az storage account create \
  -n sttfstate$(openssl rand -hex 3) \
  -g rg-tfstate \
  -l francecentral \
  --sku Standard_LRS

az storage container create \
  -n tfstate \
  --account-name <storage-account-name>
```

Then uncomment the `backend "azurerm"` block in `terraform/main.tf` and fill in the values.

---

## Step 4 — Deploy infrastructure with Terraform

```bash
cd terraform

terraform init
terraform plan -out=tfplan
terraform apply tfplan
```

This creates (all in ~8-12 minutes):
- Resource group
- VNet with AKS and DB subnets + NSGs
- Azure Container Registry
- Log Analytics workspace + Application Insights
- AKS cluster (1x Standard_B2s_v2 node)
- PostgreSQL Flexible Server (private, VNet-only)

Save the outputs — you'll need them for the pipeline:

```bash
terraform output acr_login_server    # e.g. acrXXXXXX.azurecr.io
terraform output aks_cluster_name
terraform output resource_group_name

# Sensitive outputs:
terraform output -raw app_insights_connection_string
terraform output -raw db_password
```

---

## Step 5 — Connect kubectl to your cluster

```bash
# Use the exact command from Terraform output:
terraform output kubectl_config_command
# Run that command, e.g.:
az aks get-credentials --resource-group rg-aksdemo-dev --name aks-aksdemo-dev

kubectl get nodes   # should show 1 node Ready
```

---

## Step 6 — Store App Insights secret in Kubernetes

```bash
kubectl create secret generic app-secrets \
  --from-literal=appinsights-connection-string="$(terraform output -raw app_insights_connection_string)"
```

---

## Step 7 — Test the app locally (optional)

```bash
cd app
go run main.go &

curl http://localhost:8080/
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
```

---

## Step 8 — Set up Azure DevOps pipeline

### 8a. Create a free Azure DevOps organisation

1. Go to https://dev.azure.com
2. Sign in with the same Microsoft account as your Azure subscription
3. Create an organisation and a project (e.g. `aks-microservice`)

### 8b. Push your code

```bash
git remote add origin https://dev.azure.com/<your-org>/aks-microservice/_git/aks-microservice
git push -u origin main
```

Or push to GitHub and connect Azure DevOps to GitHub repos.

### 8c. Create a Service Connection

In Azure DevOps:
1. Project Settings → Service connections → New service connection
2. Choose **Azure Resource Manager** → **Service principal (automatic)**
3. Select your subscription, leave resource group blank (subscription-level)
4. Name it exactly: `azure-sc` (this matches `AZURE_SERVICE_CONNECTION` in the pipeline)

### 8d. Create a Variable Group

Project Settings → Pipelines → Library → + Variable group

Name: `aks-microservice-vars`

| Variable | Value | Secret? |
|---|---|---|
| `AZURE_SERVICE_CONNECTION` | `azure-sc` | No |
| `ACR_NAME` | `acrXXXXXX` (from tf output) | No |
| `ACR_LOGIN_SERVER` | `acrXXXXXX.azurecr.io` | No |
| `AKS_CLUSTER_NAME` | `aks-aksdemo-dev` (from tf output) | No |
| `RESOURCE_GROUP` | `rg-aksdemo-dev` (from tf output) | No |

### 8e. Create the pipeline

1. Pipelines → New pipeline → Azure Repos Git (or GitHub)
2. Select your repository
3. Choose **Existing Azure Pipelines YAML file**
4. Path: `/.azuredevops/azure-pipelines.yml`
5. Save and run

---

## Step 9 — Verify the deployment

After the pipeline finishes (~5 min):

```bash
kubectl get pods
kubectl get svc

# Get the external IP (may take 1-2 min to provision the load balancer)
export IP=$(kubectl get svc aks-microservice-aks-app -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo $IP

curl http://$IP/
curl http://$IP/healthz
```

Expected responses:
```json
// GET /
{"message":"AKS Microservice is running","service":"aks-microservice"}

// GET /healthz
{"status":"ok","timestamp":"...","version":"42","hostname":"..."}
```

---

## Step 10 — Azure Monitor & App Insights

### View AKS metrics
Azure Portal → Monitor → Metrics → select your AKS cluster

Useful metrics: `node_cpu_usage_percentage`, `node_memory_rss_percentage`, `kube_pod_status_phase`

### View App Insights
Azure Portal → Application Insights → `appi-aksdemo-dev`

- Live Metrics: real-time request rate
- Failures: any 5xx errors
- Performance: response time percentiles

### View AKS logs (Log Analytics)
Portal → Log Analytics workspace → Logs

Example KQL queries:
```kql
// All pod events from the last hour
KubePodInventory
| where TimeGenerated > ago(1h)
| project TimeGenerated, Name, Namespace, PodStatus

// Container logs
ContainerLog
| where TimeGenerated > ago(30m)
| where ContainerName contains "aks-app"
| project TimeGenerated, LogEntry
```

---

## Tear down (avoid charges)

```bash
cd terraform
terraform destroy
```

This deletes everything created — AKS, ACR, PostgreSQL, VNet, App Insights.
The resource group `rg-tfstate` (if you created it) must be deleted separately:

```bash
az group delete -n rg-tfstate --yes
```

---

## Project structure

```
aks-microservice/
├── app/
│   ├── main.go          # Go HTTP server
│   ├── go.mod
│   └── Dockerfile       # multi-stage, scratch final image
├── terraform/
│   ├── main.tf          # AKS, ACR, PostgreSQL, VNet, NSGs, App Insights
│   ├── variables.tf
│   ├── outputs.tf
│   └── terraform.tfvars.example
├── helm/
│   └── aks-app/
│       ├── Chart.yaml
│       ├── values.yaml
│       └── templates/
│           ├── deployment.yaml
│           ├── service.yaml
│           ├── hpa.yaml
│           └── _helpers.tpl
├── .azuredevops/
│   └── azure-pipelines.yml
└── README.md
```

---

## Costs (student subscription estimate)

| Resource | SKU | Est. cost |
|---|---|---|
| AKS node (1x) | Standard_B2s_v2 | ~$60/mo |
| PostgreSQL | B_Standard_B1ms | ~$15/mo |
| ACR | Basic | ~$5/mo |
| Log Analytics | PerGB2018 (30-day) | ~$2/mo |
| Load Balancer | Standard | ~$18/mo |
| **Total** | | **~$100/mo** |

Run `terraform destroy` when not testing to avoid charges.
Azure for Students gives $100 credit — this project fits in one month of testing.
