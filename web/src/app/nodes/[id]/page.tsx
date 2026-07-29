'use client';

import { useEffect, useState } from 'react';
import { useParams, useRouter } from 'next/navigation';
import { nodesAPI } from '@/lib/api';
import {
  ArrowLeft, Server, Activity, Cpu, HardDrive, Network as NetworkIcon,
  Wifi, AlertCircle, Clock, Key, RotateCw, PowerOff, Code
} from 'lucide-react';

export default function NodeDetailPage() {
  const params = useParams();
  const router = useRouter();
  const nodeId = params.id as string;

  const [node, setNode] = useState<any>(null);
  const [metrics, setMetrics] = useState<any[]>([]);
  const [config, setConfig] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [activeTab, setActiveTab] = useState('overview');

  useEffect(() => { loadAll(); }, [nodeId]);

  const loadAll = async () => {
    try {
      const [nodeResp, metricsResp, configResp] = await Promise.allSettled([
        nodesAPI.get(nodeId),
        nodesAPI.getMetrics(nodeId),
        nodesAPI.getConfig(nodeId),
      ]);
      if (nodeResp.status === 'fulfilled') setNode(nodeResp.value.data.data || nodeResp.value.data);
      if (metricsResp.status === 'fulfilled') setMetrics(metricsResp.value.data.data || []);
      if (configResp.status === 'fulfilled') setConfig(configResp.value.data);
    } catch (err) { console.error(err); }
    finally { setLoading(false); }
  };

  const handleRotateToken = async () => {
    if (!confirm('Rotate node token? Old token will be immediately revoked.')) return;
    try {
      const resp = await nodesAPI.rotateToken(nodeId);
      alert(`New token: ${resp.data.token}`);
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDisable = async () => {
    if (!confirm('Disable this node?')) return;
    try { await nodesAPI.disable(nodeId); loadAll(); }
    catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const statusColors: Record<string, string> = {
    ONLINE: 'bg-green-100 text-green-700',
    OFFLINE: 'bg-red-100 text-red-700',
    PENDING: 'bg-blue-100 text-blue-700',
    DEGRADED: 'bg-yellow-100 text-yellow-700',
    CONFIG_ERROR: 'bg-orange-100 text-orange-700',
    AUTH_ERROR: 'bg-red-100 text-red-700',
  };

  if (loading) return <div className="text-center text-slate-400 py-8">Loading...</div>;
  if (!node) return <div className="text-center text-slate-400 py-8">Node not found</div>;

  const tabs = [
    { id: 'overview', label: 'Overview', icon: Server },
    { id: 'metrics', label: 'Metrics', icon: Activity },
    { id: 'config', label: 'Config', icon: Code },
  ];

  return (
    <div>
      {/* Header */}
      <div className="flex items-center gap-4 mb-6">
        <button onClick={() => router.back()} className="text-slate-400 hover:text-slate-600">
          <ArrowLeft className="w-5 h-5" />
        </button>
        <div className="flex-1">
          <div className="flex items-center gap-3">
            <h1 className="text-2xl font-bold text-slate-800">{node.name}</h1>
            <span className={`px-2 py-1 text-xs rounded-full ${statusColors[node.status] || 'bg-slate-100'}`}>
              {node.status}
            </span>
          </div>
          <p className="text-sm text-slate-500">
            {node.node_type} {node.is_hub && '• Hub'} • ID: {node.id}
          </p>
        </div>
        <div className="flex gap-2">
          <button onClick={handleRotateToken} className="flex items-center gap-1 px-3 py-1.5 text-sm bg-slate-100 text-slate-700 rounded hover:bg-slate-200">
            <RotateCw className="w-3 h-3" /> Rotate Token
          </button>
          <button onClick={handleDisable} className="flex items-center gap-1 px-3 py-1.5 text-sm bg-orange-100 text-orange-700 rounded hover:bg-orange-200">
            <PowerOff className="w-3 h-3" /> Disable
          </button>
        </div>
      </div>

      {/* Tabs */}
      <div className="flex gap-1 mb-6 border-b border-slate-200">
        {tabs.map(t => {
          const Icon = t.icon;
          return (
            <button
              key={t.id}
              onClick={() => setActiveTab(t.id)}
              className={`flex items-center gap-2 px-4 py-2 text-sm font-medium border-b-2 transition ${
                activeTab === t.id
                  ? 'border-blue-600 text-blue-600'
                  : 'border-transparent text-slate-500 hover:text-slate-700'
              }`}
            >
              <Icon className="w-4 h-4" />
              {t.label}
            </button>
          );
        })}
      </div>

      {/* Overview Tab */}
      {activeTab === 'overview' && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
          <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6">
            <h2 className="text-lg font-semibold mb-4">Node Information</h2>
            <div className="space-y-3 text-sm">
              <div className="flex justify-between">
                <span className="text-slate-500">Tunnel IPv4</span>
                <code className="text-slate-700">{node.tunnel_ipv4 || 'Not assigned'}</code>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Public Key</span>
                <code className="text-slate-700 text-xs">{node.public_key?.substring(0, 20)}...{node.public_key?.substring(-8)}</code>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Listen Port</span>
                <span className="text-slate-700">{node.listen_port || 51820}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Endpoint</span>
                <span className="text-slate-700">{node.endpoint_address || 'Auto'}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Network ID</span>
                <span className="text-slate-700 font-mono text-xs">{node.network_id}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Site ID</span>
                <span className="text-slate-700 font-mono text-xs">{node.site_id || '-'}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Agent Version</span>
                <span className="text-slate-700">{node.agent_version || 'Unknown'}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Enrolled At</span>
                <span className="text-slate-700">{node.enrolled_at || 'Not enrolled'}</span>
              </div>
            </div>
          </div>

          <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6">
            <h2 className="text-lg font-semibold mb-4">Heartbeat</h2>
            <div className="space-y-3 text-sm">
              <div className="flex justify-between">
                <span className="text-slate-500">Last Heartbeat</span>
                <span className="text-slate-700">{node.last_heartbeat_at || 'Never'}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Config Version</span>
                <span className="text-slate-700">v{node.config_version || 0}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-500">Config Status</span>
                <span className={`px-2 py-0.5 text-xs rounded ${node.config_status === 'APPLIED' ? 'bg-green-100 text-green-700' : 'bg-yellow-100 text-yellow-700'}`}>
                  {node.config_status || 'PENDING'}
                </span>
              </div>
            </div>

            <div className="mt-4 pt-4 border-t border-slate-200">
              <div className="flex items-center gap-2 mb-2">
                <Clock className="w-4 h-4 text-slate-400" />
                <span className="text-sm text-slate-600">Recent Events</span>
              </div>
              <div className="space-y-1">
                {(node.recent_events || []).map((ev: any, i: number) => (
                  <div key={i} className="flex items-center gap-2 text-xs text-slate-500">
                    <AlertCircle className="w-3 h-3" />
                    <span>{ev.event_type}</span>
                    <span className="ml-auto">{new Date(ev.timestamp).toLocaleTimeString()}</span>
                  </div>
                ))}
                {(!node.recent_events || node.recent_events.length === 0) && (
                  <div className="text-xs text-slate-400">No recent events</div>
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Metrics Tab */}
      {activeTab === 'metrics' && (
        <div>
          {/* Latest System Metrics */}
          {metrics.length > 0 && (() => {
            const latest = metrics[0];
            return (
              <div className="grid grid-cols-1 md:grid-cols-4 gap-4 mb-6">
                <div className="bg-white rounded-lg border border-slate-200 p-4">
                  <div className="flex items-center gap-2 mb-2">
                    <Cpu className="w-4 h-4 text-blue-500" />
                    <span className="text-sm text-slate-500">CPU Usage</span>
                  </div>
                  <div className="text-2xl font-bold text-slate-800">{latest.cpu_usage?.toFixed(1) || '0'}%</div>
                </div>
                <div className="bg-white rounded-lg border border-slate-200 p-4">
                  <div className="flex items-center gap-2 mb-2">
                    <HardDrive className="w-4 h-4 text-green-500" />
                    <span className="text-sm text-slate-500">Memory</span>
                  </div>
                  <div className="text-2xl font-bold text-slate-800">{latest.memory_usage?.toFixed(1) || '0'}%</div>
                </div>
                <div className="bg-white rounded-lg border border-slate-200 p-4">
                  <div className="flex items-center gap-2 mb-2">
                    <Activity className="w-4 h-4 text-orange-500" />
                    <span className="text-sm text-slate-500">Load Avg</span>
                  </div>
                  <div className="text-2xl font-bold text-slate-800">{latest.load_avg?.toFixed(2) || '0.00'}</div>
                </div>
                <div className="bg-white rounded-lg border border-slate-200 p-4">
                  <div className="flex items-center gap-2 mb-2">
                    <Server className="w-4 h-4 text-purple-500" />
                    <span className="text-sm text-slate-500">Hostname</span>
                  </div>
                  <div className="text-sm font-bold text-slate-800 truncate">{latest.hostname || node.name}</div>
                </div>
              </div>
            );
          })()}

          {/* Metrics History Table */}
          <div className="bg-white rounded-lg shadow-sm border border-slate-200 overflow-hidden">
            <div className="px-4 py-3 border-b border-slate-200">
              <h2 className="font-semibold text-slate-800">Metrics History</h2>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full">
                <thead className="bg-slate-50 border-b border-slate-200">
                  <tr>
                    <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Time</th>
                    <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">CPU</th>
                    <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Memory</th>
                    <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Load</th>
                    <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">OS</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200">
                  {metrics.map((m, i) => (
                    <tr key={i} className="hover:bg-slate-50">
                      <td className="px-4 py-3 text-sm text-slate-500">{new Date(m.timestamp || m.created_at).toLocaleString()}</td>
                      <td className="px-4 py-3 text-sm">{m.cpu_usage?.toFixed(1) || '0'}%</td>
                      <td className="px-4 py-3 text-sm">{m.memory_usage?.toFixed(1) || '0'}%</td>
                      <td className="px-4 py-3 text-sm">{m.load_avg?.toFixed(2) || '0.00'}</td>
                      <td className="px-4 py-3 text-sm text-slate-500">{m.operating_system || '-'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {metrics.length === 0 && <div className="text-center text-slate-400 py-8">No metrics data yet</div>}
            </div>
          </div>
        </div>
      )}

      {/* Config Tab */}
      {activeTab === 'config' && (
        <div className="bg-white rounded-lg shadow-sm border border-slate-200 overflow-hidden">
          <div className="px-4 py-3 border-b border-slate-200 flex items-center justify-between">
            <h2 className="font-semibold text-slate-800">WireGuard Configuration</h2>
            {config?.version && (
              <span className="px-2 py-1 text-xs bg-blue-100 text-blue-700 rounded">Version {config.version}</span>
            )}
          </div>
          <div className="p-4">
            {config?.config ? (
              <pre className="text-xs font-mono bg-slate-900 text-slate-100 p-4 rounded-lg overflow-x-auto">
                {JSON.stringify(config.config, null, 2)}
              </pre>
            ) : config?.config_content ? (
              <pre className="text-xs font-mono bg-slate-900 text-slate-100 p-4 rounded-lg overflow-x-auto">
                {config.config_content}
              </pre>
            ) : (
              <div className="text-center text-slate-400 py-8">No configuration generated yet</div>
            )}
          </div>
          {config?.signature && (
            <div className="px-4 py-3 border-t border-slate-200 bg-slate-50">
              <div className="flex items-center gap-2 text-xs text-slate-500">
                <Key className="w-3 h-3" />
                Signature: <code className="font-mono">{config.signature.substring(0, 40)}...</code>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
