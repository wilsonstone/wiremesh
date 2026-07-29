'use client';

import { useEffect, useState } from 'react';
import { nodesAPI, networksAPI } from '@/lib/api';
import { Plus, Server, Trash2, Key, PowerOff, Copy, CheckCircle, XCircle } from 'lucide-react';
import Link from 'next/link';

export default function NodesPage() {
  const [nodes, setNodes] = useState<any[]>([]);
  const [networks, setNetworks] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState({ network_id: '', name: '', node_type: 'GATEWAY', is_hub: false, site_id: '' });
  const [enrollment, setEnrollment] = useState<{ [key: string]: string }>({});
  const [copied, setCopied] = useState<string>('');

  useEffect(() => { loadNodes(); loadNetworks(); }, []);

  const loadNodes = async () => {
    try {
      const resp = await nodesAPI.list();
      setNodes(resp.data.data || []);
    } catch (err) { console.error(err); }
    finally { setLoading(false); }
  };

  const loadNetworks = async () => {
    try {
      const resp = await networksAPI.list();
      setNetworks(resp.data.data || []);
    } catch (err) {}
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await nodesAPI.create(form);
      setShowCreate(false);
      setForm({ network_id: '', name: '', node_type: 'GATEWAY', is_hub: false, site_id: '' });
      loadNodes();
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleGenerateEnrollment = async (id: string) => {
    try {
      const resp = await nodesAPI.generateEnrollment(id);
      setEnrollment({ ...enrollment, [id]: resp.data.install_command });
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDisable = async (id: string) => {
    if (!confirm('Disable this node? It will go offline.')) return;
    try { await nodesAPI.disable(id); loadNodes(); }
    catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleRotateToken = async (id: string) => {
    if (!confirm('Rotate node token? The old token will be immediately revoked.')) return;
    try {
      const resp = await nodesAPI.rotateToken(id);
      alert(`New token: ${resp.data.token}`);
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Delete this node? This cannot be undone.')) return;
    try { await nodesAPI.delete(id); loadNodes(); }
    catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const copyText = (text: string, id: string) => {
    navigator.clipboard.writeText(text);
    setCopied(id);
    setTimeout(() => setCopied(''), 2000);
  };

  const statusBadge = (status: string) => {
    const colors: Record<string, string> = {
      ONLINE: 'bg-green-100 text-green-700', OFFLINE: 'bg-red-100 text-red-700',
      PENDING: 'bg-blue-100 text-blue-700', DEGRADED: 'bg-yellow-100 text-yellow-700',
      CONFIG_ERROR: 'bg-orange-100 text-orange-700', AUTH_ERROR: 'bg-red-100 text-red-700',
    };
    return colors[status] || 'bg-slate-100 text-slate-700';
  };

  if (loading) return <div className="text-center text-slate-400 py-8">Loading...</div>;

  return (
    <div>
      <div className="flex justify-between items-center mb-6">
        <h1 className="text-2xl font-bold text-slate-800">Nodes</h1>
        <button onClick={() => setShowCreate(!showCreate)} className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700">
          <Plus className="w-4 h-4" /> Add Node
        </button>
      </div>

      {showCreate && (
        <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6 mb-6">
          <h2 className="text-lg font-semibold mb-4">Add Node</h2>
          <form onSubmit={handleCreate} className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium mb-1">Name</label>
              <input value={form.name} onChange={e => setForm({...form, name: e.target.value})} className="w-full px-3 py-2 border rounded" required />
            </div>
            <div>
              <label className="block text-sm font-medium mb-1">Network</label>
              <select value={form.network_id} onChange={e => setForm({...form, network_id: e.target.value})} className="w-full px-3 py-2 border rounded" required>
                <option value="">Select...</option>
                {networks.map(n => <option key={n.id} value={n.id}>{n.name}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-sm font-medium mb-1">Type</label>
              <select value={form.node_type} onChange={e => setForm({...form, node_type: e.target.value})} className="w-full px-3 py-2 border rounded">
                <option value="GATEWAY">Gateway</option>
                <option value="HUB">Hub</option>
                <option value="RELAY">Relay</option>
                <option value="SERVER">Server</option>
                <option value="CLIENT">Client</option>
              </select>
            </div>
            <div className="flex items-center pt-7">
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={form.is_hub} onChange={e => setForm({...form, is_hub: e.target.checked})} />
                <span className="text-sm">Is Hub Node</span>
              </label>
            </div>
            <div className="col-span-2 flex gap-2">
              <button type="submit" className="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700">Create</button>
              <button type="button" onClick={() => setShowCreate(false)} className="px-4 py-2 bg-slate-200 rounded">Cancel</button>
            </div>
          </form>
        </div>
      )}

      <div className="bg-white rounded-lg shadow-sm border border-slate-200 overflow-hidden">
        <table className="w-full">
          <thead className="bg-slate-50 border-b border-slate-200">
            <tr>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Name</th>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Type</th>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Tunnel IP</th>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Status</th>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Hub</th>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Last Heartbeat</th>
              <th className="px-4 py-3 text-left text-xs font-medium text-slate-500 uppercase">Actions</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-200">
            {nodes.map((node) => (
              <>
                <tr key={node.id} className="hover:bg-slate-50">
                  <td className="px-4 py-3">
                    <Link href={`/nodes/${node.id}`} className="font-medium text-blue-600 hover:underline">{node.name}</Link>
                  </td>
                  <td className="px-4 py-3 text-sm text-slate-600">{node.node_type}</td>
                  <td className="px-4 py-3 text-sm"><code className="bg-slate-100 px-1 rounded text-xs">{node.tunnel_ipv4 || '-'}</code></td>
                  <td className="px-4 py-3">
                    <span className={`px-2 py-1 text-xs rounded-full ${statusBadge(node.status)}`}>{node.status}</span>
                  </td>
                  <td className="px-4 py-3">{node.is_hub && <CheckCircle className="w-4 h-4 text-blue-600" />}</td>
                  <td className="px-4 py-3 text-sm text-slate-500">{node.last_heartbeat_at || 'Never'}</td>
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <button onClick={() => handleGenerateEnrollment(node.id)} title="Enrollment Command" className="text-slate-400 hover:text-blue-600">
                        <Key className="w-4 h-4" />
                      </button>
                      <button onClick={() => handleRotateToken(node.id)} title="Rotate Token" className="text-slate-400 hover:text-blue-600">
                        <Server className="w-4 h-4" />
                      </button>
                      <button onClick={() => handleDisable(node.id)} title="Disable" className="text-slate-400 hover:text-orange-600">
                        <PowerOff className="w-4 h-4" />
                      </button>
                      <button onClick={() => handleDelete(node.id)} title="Delete" className="text-slate-400 hover:text-red-600">
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </div>
                  </td>
                </tr>
                {enrollment[node.id] && (
                  <tr className="bg-blue-50">
                    <td colSpan={7} className="px-4 py-3">
                      <div className="flex items-center gap-2">
                        <code className="flex-1 text-xs bg-white border rounded px-3 py-2 overflow-x-auto">{enrollment[node.id]}</code>
                        <button onClick={() => copyText(enrollment[node.id], node.id)} className="px-2 py-1 text-sm bg-blue-600 text-white rounded">
                          {copied === node.id ? <CheckCircle className="w-4 h-4" /> : <Copy className="w-4 h-4" />}
                        </button>
                        <button onClick={() => setEnrollment({ ...enrollment, [node.id]: '' })} className="text-slate-400 hover:text-red-600">
                          <XCircle className="w-4 h-4" />
                        </button>
                      </div>
                    </td>
                  </tr>
                )}
              </>
            ))}
          </tbody>
        </table>
        {nodes.length === 0 && <div className="text-center text-slate-400 py-12">No nodes yet</div>}
      </div>
    </div>
  );
}
