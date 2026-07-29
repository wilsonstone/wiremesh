'use client';

import { useEffect, useState } from 'react';
import { routesAPI, networksAPI, nodesAPI } from '@/lib/api';
import { Plus, Route as RouteIcon, Trash2 } from 'lucide-react';

export default function RoutesPage() {
  const [routes, setRoutes] = useState<any[]>([]);
  const [networks, setNetworks] = useState<any[]>([]);
  const [nodes, setNodes] = useState<any[]>([]);
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState({ network_id: '', destination_cidr: '', next_hop_node_id: '', metric: 100, route_type: 'STATIC', description: '' });

  useEffect(() => { loadRoutes(); loadNetworks(); loadNodes(); }, []);

  const loadRoutes = async () => {
    try { const resp = await routesAPI.list(); setRoutes(resp.data.data || []); } catch {}
  };
  const loadNetworks = async () => {
    try { const resp = await networksAPI.list(); setNetworks(resp.data.data || []); } catch {}
  };
  const loadNodes = async () => {
    try { const resp = await nodesAPI.list(); setNodes(resp.data.data || []); } catch {}
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    try { await routesAPI.create(form); setShowCreate(false); loadRoutes(); }
    catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Delete this route?')) return;
    try { await routesAPI.delete(id); loadRoutes(); } catch {}
  };

  const getNodeName = (id: string) => nodes.find(n => n.id === id)?.name || id.substring(0, 8);

  return (
    <div>
      <div className="flex justify-between items-center mb-6">
        <h1 className="text-2xl font-bold">Routes</h1>
        <button onClick={() => setShowCreate(!showCreate)} className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg">
          <Plus className="w-4 h-4" /> Add Route
        </button>
      </div>

      {showCreate && (
        <div className="bg-white rounded-lg shadow-sm border p-6 mb-6">
          <form onSubmit={handleCreate} className="grid grid-cols-2 gap-4">
            <select value={form.network_id} onChange={e => setForm({...form, network_id: e.target.value})} className="px-3 py-2 border rounded" required>
              <option value="">Select Network</option>
              {networks.map(n => <option key={n.id} value={n.id}>{n.name}</option>)}
            </select>
            <input placeholder="Destination CIDR (e.g. 192.168.10.0/24)" value={form.destination_cidr} onChange={e => setForm({...form, destination_cidr: e.target.value})} className="px-3 py-2 border rounded" required />
            <select value={form.next_hop_node_id} onChange={e => setForm({...form, next_hop_node_id: e.target.value})} className="px-3 py-2 border rounded">
              <option value="">Next Hop Node (optional)</option>
              {nodes.map(n => <option key={n.id} value={n.id}>{n.name}</option>)}
            </select>
            <select value={form.route_type} onChange={e => setForm({...form, route_type: e.target.value})} className="px-3 py-2 border rounded">
              <option value="STATIC">Static</option>
              <option value="CONNECTED">Connected</option>
              <option value="DEFAULT">Default</option>
              <option value="EXIT_NODE">Exit Node</option>
              <option value="FAILOVER">Failover</option>
            </select>
            <input type="number" placeholder="Metric" value={form.metric} onChange={e => setForm({...form, metric: +e.target.value})} className="px-3 py-2 border rounded" />
            <input placeholder="Description" value={form.description} onChange={e => setForm({...form, description: e.target.value})} className="px-3 py-2 border rounded" />
            <div className="col-span-2 flex gap-2">
              <button type="submit" className="px-4 py-2 bg-blue-600 text-white rounded">Create</button>
              <button type="button" onClick={() => setShowCreate(false)} className="px-4 py-2 bg-slate-200 rounded">Cancel</button>
            </div>
          </form>
        </div>
      )}

      <div className="bg-white rounded-lg shadow-sm border overflow-hidden">
        <table className="w-full">
          <thead className="bg-slate-50 border-b">
            <tr>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Destination</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Next Hop</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Type</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Metric</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Actions</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-200">
            {routes.map(r => (
              <tr key={r.id} className="hover:bg-slate-50">
                <td className="px-4 py-3"><code className="bg-slate-100 px-1 rounded text-xs">{r.destination_cidr}</code></td>
                <td className="px-4 py-3 text-sm">{r.next_hop_node_id ? getNodeName(r.next_hop_node_id) : '-'}</td>
                <td className="px-4 py-3"><span className="px-2 py-1 text-xs bg-blue-100 text-blue-700 rounded">{r.route_type}</span></td>
                <td className="px-4 py-3 text-sm">{r.metric}</td>
                <td className="px-4 py-3">
                  <button onClick={() => handleDelete(r.id)} className="text-slate-400 hover:text-red-600"><Trash2 className="w-4 h-4" /></button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {routes.length === 0 && <div className="text-center text-slate-400 py-12">No routes yet</div>}
      </div>
    </div>
  );
}
