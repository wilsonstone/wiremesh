'use client';

import { useEffect, useState } from 'react';
import { networksAPI } from '@/lib/api';
import { Plus, Network as NetworkIcon, Trash2, Map } from 'lucide-react';
import Link from 'next/link';

export default function NetworksPage() {
  const [networks, setNetworks] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState({
    name: '', topology_type: 'HUB_SPOKE', tunnel_cidr_ipv4: '10.200.0.0/16',
    mtu: 1380, listen_port: 51820, description: '',
  });

  useEffect(() => { loadNetworks(); }, []);

  const loadNetworks = async () => {
    try {
      const resp = await networksAPI.list();
      setNetworks(resp.data.data || []);
    } catch (err) { console.error(err); }
    finally { setLoading(false); }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await networksAPI.create(form);
      setShowCreate(false);
      setForm({ name: '', topology_type: 'HUB_SPOKE', tunnel_cidr_ipv4: '10.200.0.0/16', mtu: 1380, listen_port: 51820, description: '' });
      loadNetworks();
    } catch (err: any) {
      alert(err.response?.data?.error || 'Failed to create network');
    }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Delete this network? All nodes and peers will be removed.')) return;
    try {
      await networksAPI.delete(id);
      loadNetworks();
    } catch (err: any) {
      alert(err.response?.data?.error || 'Failed to delete');
    }
  };

  if (loading) return <div className="text-center text-slate-400 py-8">Loading...</div>;

  return (
    <div>
      <div className="flex justify-between items-center mb-6">
        <h1 className="text-2xl font-bold text-slate-800">Networks</h1>
        <button onClick={() => setShowCreate(!showCreate)} className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700">
          <Plus className="w-4 h-4" /> New Network
        </button>
      </div>

      {showCreate && (
        <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6 mb-6">
          <h2 className="text-lg font-semibold mb-4">Create Network</h2>
          <form onSubmit={handleCreate} className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-slate-700 mb-1">Name</label>
              <input value={form.name} onChange={e => setForm({...form, name: e.target.value})} className="w-full px-3 py-2 border rounded" required />
            </div>
            <div>
              <label className="block text-sm font-medium text-slate-700 mb-1">Topology</label>
              <select value={form.topology_type} onChange={e => setForm({...form, topology_type: e.target.value})} className="w-full px-3 py-2 border rounded">
                <option value="HUB_SPOKE">Hub-Spoke</option>
                <option value="FULL_MESH">Full Mesh</option>
                <option value="PARTIAL_MESH">Partial Mesh</option>
              </select>
            </div>
            <div>
              <label className="block text-sm font-medium text-slate-700 mb-1">Tunnel CIDR</label>
              <input value={form.tunnel_cidr_ipv4} onChange={e => setForm({...form, tunnel_cidr_ipv4: e.target.value})} className="w-full px-3 py-2 border rounded" required />
            </div>
            <div>
              <label className="block text-sm font-medium text-slate-700 mb-1">MTU</label>
              <input type="number" value={form.mtu} onChange={e => setForm({...form, mtu: +e.target.value})} className="w-full px-3 py-2 border rounded" />
            </div>
            <div className="col-span-2">
              <label className="block text-sm font-medium text-slate-700 mb-1">Description</label>
              <input value={form.description} onChange={e => setForm({...form, description: e.target.value})} className="w-full px-3 py-2 border rounded" />
            </div>
            <div className="col-span-2 flex gap-2">
              <button type="submit" className="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700">Create</button>
              <button type="button" onClick={() => setShowCreate(false)} className="px-4 py-2 bg-slate-200 rounded">Cancel</button>
            </div>
          </form>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {networks.map((net) => (
          <div key={net.id} className="bg-white rounded-lg shadow-sm border border-slate-200 p-5 hover:shadow-md transition">
            <div className="flex items-start justify-between mb-3">
              <div className="flex items-center gap-2">
                <NetworkIcon className="w-5 h-5 text-blue-600" />
                <h3 className="font-semibold text-slate-800">{net.name}</h3>
              </div>
              <span className={`px-2 py-1 text-xs rounded-full ${net.topology_type === 'HUB_SPOKE' ? 'bg-blue-100 text-blue-700' : 'bg-purple-100 text-purple-700'}`}>
                {net.topology_type}
              </span>
            </div>
            <p className="text-sm text-slate-500 mb-3">{net.description || 'No description'}</p>
            <div className="space-y-1 text-sm text-slate-600">
              <div>Tunnel: <code className="text-xs bg-slate-100 px-1 rounded">{net.tunnel_cidr_ipv4}</code></div>
              <div>MTU: {net.mtu} | Port: {net.listen_port}</div>
            </div>
            <div className="flex items-center gap-3 mt-4 pt-3 border-t border-slate-100">
              <Link href={`/topology?network=${net.id}`} className="text-sm text-blue-600 hover:underline flex items-center gap-1">
                <Map className="w-3.5 h-3.5" /> Topology
              </Link>
              <button onClick={() => handleDelete(net.id)} className="text-sm text-red-500 hover:underline flex items-center gap-1 ml-auto">
                <Trash2 className="w-3.5 h-3.5" /> Delete
              </button>
            </div>
          </div>
        ))}
      </div>

      {networks.length === 0 && (
        <div className="text-center text-slate-400 py-12">
          <NetworkIcon className="w-12 h-12 mx-auto mb-4 opacity-50" />
          <p>No networks yet. Create your first network to get started.</p>
        </div>
      )}
    </div>
  );
}
