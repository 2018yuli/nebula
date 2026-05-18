# Kubernetes Config

This directory intentionally contains only a placeholder kubeconfig in `config`.

Do not commit a real kubeconfig. A real kubeconfig can contain cluster addresses,
certificates, and private keys.

## Download or create the real file

Choose the source that matches your cluster:

- kubeadm or a control-plane node:

  ```sh
  scp user@CONTROL_PLANE_HOST:/etc/kubernetes/admin.conf ./config/config
  chmod 600 ./config/config
  ```

- Existing workstation kubeconfig:

  ```sh
  cp ~/.kube/config ./config/config
  chmod 600 ./config/config
  ```

- Managed Kubernetes:

  Use your provider CLI to write kubeconfig, then copy or export it to
  `./config/config`.

  ```sh
  aws eks update-kubeconfig --name CLUSTER_NAME --region REGION
  gcloud container clusters get-credentials CLUSTER_NAME --zone ZONE
  az aks get-credentials --resource-group RESOURCE_GROUP --name CLUSTER_NAME
  ```

After downloading the file, verify that it works:

```sh
KUBECONFIG=./config/config kubectl config current-context
KUBECONFIG=./config/config kubectl get nodes
```
