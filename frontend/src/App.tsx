import { FormEvent, useEffect, useMemo, useRef, useState } from "react";
import dayjs from "dayjs";
import relativeTime from "dayjs/plugin/relativeTime";

import client from "./api/client";
import "./App.css";

dayjs.extend(relativeTime);

type Cluster = {
  id: string;
  name: string;
  description?: string;
  contexts: string[];
  currentContext: string;
  createdAt: string;
};

type Namespace = {
  name: string;
};

type Pod = {
  name: string;
  namespace: string;
  status: string;
  podIP?: string;
  nodeName?: string;
  hostIP?: string;
  restartCount: number;
  createdAt: string;
  containers: string[];
};

type AlertState = {
  type: "error" | "success";
  message: string;
} | null;

const DEFAULT_NAMESPACE = "default";

const App = () => {
  const [clusters, setClusters] = useState<Cluster[]>([]);
  const [selectedClusterId, setSelectedClusterId] = useState<string>("");
  const [selectedContext, setSelectedContext] = useState<string>("");
  const [namespaces, setNamespaces] = useState<Namespace[]>([]);
  const [selectedNamespace, setSelectedNamespace] = useState<string>(DEFAULT_NAMESPACE);
  const [pods, setPods] = useState<Pod[]>([]);
  const [podsLoading, setPodsLoading] = useState(false);
  const [namespacesLoading, setNamespacesLoading] = useState(false);
  const [alert, setAlert] = useState<AlertState>(null);
  const [isUploading, setIsUploading] = useState(false);
  const [clusterName, setClusterName] = useState("");
  const [description, setDescription] = useState("");
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    loadClusters().catch((error) => {
      setAlert({ type: "error", message: error.message });
    });
  }, []);

useEffect(() => {
  if (!selectedClusterId) {
    setNamespaces([]);
    setSelectedNamespace(DEFAULT_NAMESPACE);
    return;
  }
  if (!selectedContext) {
    return;
  }
  loadNamespaces(selectedClusterId, selectedContext).catch((error) => {
    setAlert({ type: "error", message: error.message });
  });
}, [selectedClusterId, selectedContext]);

  const selectedCluster = useMemo(
    () => clusters.find((cluster) => cluster.id === selectedClusterId),
    [clusters, selectedClusterId]
  );

  useEffect(() => {
    if (selectedCluster) {
      if (selectedCluster.contexts.length > 0) {
        const contextToUse =
          selectedCluster.contexts.includes(selectedCluster.currentContext) && selectedCluster.currentContext
            ? selectedCluster.currentContext
            : selectedCluster.contexts[0];
        setSelectedContext(contextToUse);
      } else {
        setSelectedContext("");
      }
    }
  }, [selectedCluster]);

  const loadClusters = async () => {
    const { data } = await client.get<{ items: Cluster[] }>("/clusters");
    setClusters(data.items ?? []);
    if (data.items?.length && !selectedClusterId) {
      setSelectedClusterId(data.items[0].id);
    }
  };

  const loadNamespaces = async (clusterId: string, contextName: string) => {
    if (!clusterId) return;
    setNamespacesLoading(true);
    try {
      const { data } = await client.get<{ items: Namespace[] }>(`/clusters/${clusterId}/namespaces`, {
        params: {
          context: contextName || undefined
        }
      });
      const items = data.items ?? [];
      setNamespaces(items);
      if (items.length === 0) {
        setSelectedNamespace(DEFAULT_NAMESPACE);
        return;
      }
      const defaultNamespace =
        items.find((ns) => ns.name === DEFAULT_NAMESPACE)?.name ?? items[0].name;
      setSelectedNamespace((current) => {
        if (!current) {
          return defaultNamespace;
        }
        const exists = items.some((ns) => ns.name === current);
        return exists ? current : defaultNamespace;
      });
    } finally {
      setNamespacesLoading(false);
    }
  };

  const handleClusterChange = (clusterId: string) => {
    setSelectedClusterId(clusterId);
    setPods([]);
  };

  const handleLoadPods = async () => {
    if (!selectedClusterId) {
      setAlert({ type: "error", message: "请先选择一个集群" });
      return;
    }
    setPodsLoading(true);
    setAlert(null);
    try {
      const { data } = await client.get<{ items: Pod[] }>(`/clusters/${selectedClusterId}/pods`, {
        params: {
          namespace: selectedNamespace,
          context: selectedContext || undefined
        }
      });
      setPods(data.items ?? []);
    } catch (error) {
      const err = error as Error;
      setAlert({ type: "error", message: err.message });
    } finally {
      setPodsLoading(false);
    }
  };

  const handleUploadCluster = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (isUploading) {
      return;
    }
    const file = fileInputRef.current?.files?.[0];
    if (!file) {
      setAlert({ type: "error", message: "请先选择 kubeconfig 文件" });
      return;
    }

    setIsUploading(true);
    setAlert(null);
    try {
      const kubeconfig = await fileToBase64(file);
      const { data } = await client.post<Cluster>("/clusters", {
        name: clusterName,
        description,
        kubeconfig
      });

      setAlert({ type: "success", message: `集群 ${data.name} 导入成功` });
      setClusterName("");
      setDescription("");
      if (fileInputRef.current) {
        fileInputRef.current.value = "";
      }
      await loadClusters();
      setSelectedClusterId(data.id);
    } catch (error) {
      const err = error as Error;
      setAlert({ type: "error", message: err.message });
    } finally {
      setIsUploading(false);
    }
  };

  const handleDeleteCluster = async (clusterId: string) => {
    if (!window.confirm("确认要删除该集群吗？该操作不会删除真实集群，仅移除凭据。")) {
      return;
    }
    try {
      await client.delete(`/clusters/${clusterId}`);
      setAlert({ type: "success", message: "集群已删除" });
      await loadClusters();
      if (selectedClusterId === clusterId) {
        setSelectedClusterId("");
        setPods([]);
        setNamespaces([]);
      }
    } catch (error) {
      const err = error as Error;
      setAlert({ type: "error", message: err.message });
    }
  };

  const renderAlert = () => {
    if (!alert) return null;
    return (
      <div className={`alert ${alert.type}`}>
        <span>{alert.message}</span>
        <button type="button" onClick={() => setAlert(null)}>
          ×
        </button>
      </div>
    );
  };

  return (
    <div className="page">
      <header className="page__header">
        <h1>goboard · Kubernetes 管理台</h1>
        <p>导入 kubeconfig 凭据，快速查看集群命名空间与 Pod 状态。</p>
      </header>

      {renderAlert()}

      <section className="card">
        <h2>导入集群</h2>
        <form className="form" onSubmit={handleUploadCluster}>
          <div className="form__row">
            <label htmlFor="cluster-name">显示名称</label>
            <input
              id="cluster-name"
              type="text"
              placeholder="可选，例如：生产集群"
              value={clusterName}
              onChange={(event) => setClusterName(event.target.value)}
            />
          </div>
          <div className="form__row">
            <label htmlFor="cluster-description">备注</label>
            <input
              id="cluster-description"
              type="text"
              placeholder="可选"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
            />
          </div>
          <div className="form__row">
            <label htmlFor="cluster-file">kubeconfig 文件</label>
            <input id="cluster-file" type="file" accept=".yaml,.yml,.conf,.json" ref={fileInputRef} />
          </div>
          <button type="submit" className="button" disabled={isUploading}>
            {isUploading ? "导入中…" : "导入集群"}
          </button>
        </form>
      </section>

      <section className="card">
        <div className="card__header">
          <h2>集群列表</h2>
          <button className="button button--ghost" onClick={() => loadClusters()}>
            刷新
          </button>
        </div>

        {clusters.length === 0 ? (
          <div className="empty">暂无集群，请先导入 kubeconfig。</div>
        ) : (
          <div className="cluster-list">
            <select
              className="cluster-select"
              value={selectedClusterId}
              onChange={(event) => handleClusterChange(event.target.value)}
            >
              <option value="">请选择集群</option>
              {clusters.map((cluster) => (
                <option key={cluster.id} value={cluster.id}>
                  {cluster.name}（创建于 {dayjs(cluster.createdAt).format("YYYY-MM-DD HH:mm")}）
                </option>
              ))}
            </select>
            {selectedCluster && (
              <div className="cluster-meta">
                <p>
                  <span>当前上下文：</span>
                  {selectedCluster.currentContext}
                </p>
                {selectedCluster.description && (
                  <p>
                    <span>备注：</span>
                    {selectedCluster.description}
                  </p>
                )}
                <div className="cluster-context">
                  <label htmlFor="context-select">上下文</label>
                  <select
                    id="context-select"
                    value={selectedContext}
                    onChange={(event) => setSelectedContext(event.target.value)}
                  >
                    {selectedCluster.contexts.map((context) => (
                      <option key={context} value={context}>
                        {context}
                      </option>
                    ))}
                  </select>
                </div>
                <button
                  className="button button--danger"
                  type="button"
                  onClick={() => handleDeleteCluster(selectedCluster.id)}
                >
                  删除该集群
                </button>
              </div>
            )}
          </div>
        )}
      </section>

      <section className="card">
        <div className="card__header">
          <h2>命名空间与 Pods</h2>
          <div className="card__actions">
            <select
              value={selectedNamespace}
              onChange={(event) => setSelectedNamespace(event.target.value)}
              disabled={namespacesLoading || namespaces.length === 0}
            >
              <option value="all">全部命名空间</option>
              {namespaces.map((ns) => (
                <option key={ns.name} value={ns.name}>
                  {ns.name}
                </option>
              ))}
            </select>
            <button className="button" onClick={handleLoadPods} disabled={podsLoading}>
              {podsLoading ? "加载中…" : "刷新 Pods"}
            </button>
          </div>
        </div>
        {pods.length === 0 ? (
          <div className="empty">暂无数据，请选择集群并点击刷新。</div>
        ) : (
          <div className="table-wrapper">
            <table>
              <thead>
                <tr>
                  <th>名称</th>
                  <th>命名空间</th>
                  <th>状态</th>
                  <th>节点</th>
                  <th>Pod IP</th>
                  <th>重启次数</th>
                  <th>存活时长</th>
                  <th>容器</th>
                </tr>
              </thead>
              <tbody>
                {pods.map((pod) => (
                  <tr key={`${pod.namespace}/${pod.name}`}>
                    <td>{pod.name}</td>
                    <td>{pod.namespace}</td>
                    <td>{pod.status}</td>
                    <td>{pod.nodeName ?? "-"}</td>
                    <td>{pod.podIP ?? "-"}</td>
                    <td>{pod.restartCount}</td>
                    <td>{dayjs(pod.createdAt).fromNow(true)}</td>
                    <td>{pod.containers.join(", ")}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
};

async function fileToBase64(file: File): Promise<string> {
  const arrayBuffer = await file.arrayBuffer();
  const bytes = new Uint8Array(arrayBuffer);
  let binary = "";
  const chunkSize = 0x8000;
  for (let offset = 0; offset < bytes.length; offset += chunkSize) {
    const chunk = bytes.subarray(offset, offset + chunkSize);
    binary += String.fromCharCode.apply(null, Array.from(chunk));
  }
  return btoa(binary);
}

export default App;

