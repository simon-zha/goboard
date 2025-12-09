# goboard

基于 Go + React 的轻量级 Kubernetes Web 管理台示例。通过将 kubeconfig 凭据导入后端，提供命名空间与 Pod 的浏览能力，支持多集群集中管理。

## 项目结构

- `backend/`：Gin + client-go 实现的 REST API，负责接收 kubeconfig、校验并代理访问 Kubernetes API
- `frontend/`：Vite + React 构建的前端单页应用，用于导入凭据和查看集群资源

## 后端服务

### 环境要求

- Go 1.24+
- 可选：设置 `PORT` 环境变量自定义监听端口（默认 `8080`）

### 启动

```bash
cd backend
go run .
```

### 主要 API

- `POST /api/clusters`：导入 kubeconfig，JSON 请求体
  ```json
  {
    "name": "生产集群",
    "description": "备注，可选",
    "kubeconfig": "<base64-encoded kubeconfig>"
  }
  ```
- `GET /api/clusters`：列出所有已导入集群
- `GET /api/clusters/{id}`：查看集群详情
- `DELETE /api/clusters/{id}`：删除集群凭据
- `GET /api/clusters/{id}/namespaces?context=ctx`：列出命名空间
- `GET /api/clusters/{id}/pods?namespace=default&context=ctx`：查看指定命名空间的 Pod 列表（`namespace=all` 支持跨命名空间检索）

> 当前示例实现将 kubeconfig 仅保存在内存中，适合快速演示或本地开发。生产环境应结合安全存储、加密、审计等措施。

## 前端应用

### 环境要求

- Node.js 18+
- npm（或 pnpm / yarn）

### 安装与启动

```bash
cd frontend
npm install
npm run dev
```

开发服务器默认监听 `5173` 端口，并通过 Vite 代理将 `/api` 请求转发到 `http://localhost:8080`。

### 功能概览

- 上传 kubeconfig（本地文件 -> Base64 -> 后端校验）
- 管理多个集群并切换上下文
- 浏览命名空间、查看 Pod 基础信息（状态、节点、IP、重启次数、容器列表等）
- 简易的状态提示与错误处理

## 安全建议

- 仅通过 HTTPS 暴露服务，防止凭据在传输中泄露
- 将 kubeconfig 存放在安全存储（如密钥管理服务、加密数据库），避免明文保存/日志输出
- 根据业务需要引入用户认证、RBAC 授权与操作审计
- 建议在生产环境使用短期有效凭据或 ServiceAccount Token，并限制权限范围
