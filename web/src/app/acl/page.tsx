'use client';

import { useEffect, useState } from 'react';
import { aclAPI, networksAPI } from '@/lib/api';
import { Plus, Shield, Trash2 } from 'lucide-react';

export default function ACLPage() {
  const [policies, setPolicies] = useState<any[]>([]);
  const [networks, setNetworks] = useState<any[]>([]);
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState({ network_id: '', name: '', priority: 100, protocol: 'ANY', action: 'DENY', destination_ports: '', description: '' });

  useEffect(() => { loadPolicies(); loadNetworks(); }, []);

  const loadPolicies = async () => {
    try { const resp = await aclAPI.list(); setPolicies(resp.data.data || []); } catch {}
  };
  const loadNetworks = async () => {
    try { const resp = await networksAPI.list(); setNetworks(resp.data.data || []); } catch {}
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await aclAPI.create({
        ...form,
        destination_ports: form.destination_ports.split(',').map(s => s.trim()).filter(Boolean),
      });
      setShowCreate(false); loadPolicies();
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Delete this ACL policy?')) return;
    try { await aclAPI.delete(id); loadPolicies(); } catch {}
  };

  return (
    <div>
      <div className="flex justify-between items-center mb-6">
        <h1 className="text-2xl font-bold">ACL Policies</h1>
        <button onClick={() => setShowCreate(!showCreate)} className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg">
          <Plus className="w-4 h-4" /> Add Policy
        </button>
      </div>

      {showCreate && (
        <div className="bg-white rounded-lg shadow-sm border p-6 mb-6">
          <form onSubmit={handleCreate} className="grid grid-cols-2 gap-4">
            <input placeholder="Policy Name" value={form.name} onChange={e => setForm({...form, name: e.target.value})} className="px-3 py-2 border rounded" required />
            <select value={form.network_id} onChange={e => setForm({...form, network_id: e.target.value})} className="px-3 py-2 border rounded" required>
              <option value="">Select Network</option>
              {networks.map(n => <option key={n.id} value={n.id}>{n.name}</option>)}
            </select>
            <select value={form.protocol} onChange={e => setForm({...form, protocol: e.target.value})} className="px-3 py-2 border rounded">
              <option value="ANY">Any</option>
              <option value="TCP">TCP</option>
              <option value="UDP">UDP</option>
              <option value="ICMP">ICMP</option>
            </select>
            <select value={form.action} onChange={e => setForm({...form, action: e.target.value})} className="px-3 py-2 border rounded">
              <option value="DENY">DENY</option>
              <option value="ALLOW">ALLOW</option>
            </select>
            <input type="number" placeholder="Priority" value={form.priority} onChange={e => setForm({...form, priority: +e.target.value})} className="px-3 py-2 border rounded" />
            <input placeholder="Destination Ports (comma-separated)" value={form.destination_ports} onChange={e => setForm({...form, destination_ports: e.target.value})} className="px-3 py-2 border rounded" />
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
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Name</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Priority</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Protocol</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Action</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Ports</th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase text-slate-500">Actions</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-200">
            {policies.map(p => (
              <tr key={p.id} className="hover:bg-slate-50">
                <td className="px-4 py-3 font-medium flex items-center gap-2"><Shield className="w-4 h-4 text-slate-400" />{p.name}</td>
                <td className="px-4 py-3">{p.priority}</td>
                <td className="px-4 py-3 text-sm">{p.protocol}</td>
                <td className="px-4 py-3">
                  <span className={`px-2 py-1 text-xs rounded ${p.action === 'ALLOW' ? 'bg-green-100 text-green-700' : 'bg-red-100 text-red-700'}`}>{p.action}</span>
                </td>
                <td className="px-4 py-3 text-sm">{p.destination_ports?.join(', ') || 'All'}</td>
                <td className="px-4 py-3">
                  <button onClick={() => handleDelete(p.id)} className="text-slate-400 hover:text-red-600"><Trash2 className="w-4 h-4" /></button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {policies.length === 0 && <div className="text-center text-slate-400 py-12">No ACL policies yet</div>}
      </div>
    </div>
  );
}
