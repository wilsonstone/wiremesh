'use client';

import { useEffect, useState } from 'react';
import { sitesAPI, networksAPI } from '@/lib/api';
import { Plus, MapPin, Trash2 } from 'lucide-react';

export default function SitesPage() {
  const [sites, setSites] = useState<any[]>([]);
  const [networks, setNetworks] = useState<any[]>([]);
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState({ network_id: '', name: '', city: '', site_type: 'BRANCH', local_cidrs: '', country: 'CN' });

  useEffect(() => { loadSites(); loadNetworks(); }, []);

  const loadSites = async () => {
    try { const resp = await sitesAPI.list(); setSites(resp.data.data || []); }
    catch (err) {}
  };
  const loadNetworks = async () => {
    try { const resp = await networksAPI.list(); setNetworks(resp.data.data || []); }
    catch (err) {}
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await sitesAPI.create({ ...form, local_cidrs: form.local_cidrs.split(',').map(s => s.trim()).filter(Boolean) });
      setShowCreate(false); loadSites();
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Delete this site?')) return;
    try { await sitesAPI.delete(id); loadSites(); }
    catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  return (
    <div>
      <div className="flex justify-between items-center mb-6">
        <h1 className="text-2xl font-bold">Sites</h1>
        <button onClick={() => setShowCreate(!showCreate)} className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg">
          <Plus className="w-4 h-4" /> Add Site
        </button>
      </div>

      {showCreate && (
        <div className="bg-white rounded-lg shadow-sm border p-6 mb-6">
          <form onSubmit={handleCreate} className="grid grid-cols-2 gap-4">
            <input placeholder="Site Name" value={form.name} onChange={e => setForm({...form, name: e.target.value})} className="px-3 py-2 border rounded" required />
            <select value={form.network_id} onChange={e => setForm({...form, network_id: e.target.value})} className="px-3 py-2 border rounded" required>
              <option value="">Select Network</option>
              {networks.map(n => <option key={n.id} value={n.id}>{n.name}</option>)}
            </select>
            <input placeholder="City" value={form.city} onChange={e => setForm({...form, city: e.target.value})} className="px-3 py-2 border rounded" />
            <select value={form.site_type} onChange={e => setForm({...form, site_type: e.target.value})} className="px-3 py-2 border rounded">
              <option value="HEADQUARTERS">Headquarters</option>
              <option value="BRANCH">Branch</option>
              <option value="CLOUD">Cloud</option>
              <option value="DATA_CENTER">Data Center</option>
              <option value="HOME_OFFICE">Home Office</option>
              <option value="EDGE">Edge</option>
            </select>
            <input placeholder="LAN CIDRs (comma-separated, e.g. 192.168.10.0/24)" value={form.local_cidrs} onChange={e => setForm({...form, local_cidrs: e.target.value})} className="px-3 py-2 border rounded col-span-2" />
            <div className="col-span-2 flex gap-2">
              <button type="submit" className="px-4 py-2 bg-blue-600 text-white rounded">Create</button>
              <button type="button" onClick={() => setShowCreate(false)} className="px-4 py-2 bg-slate-200 rounded">Cancel</button>
            </div>
          </form>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {sites.map(site => (
          <div key={site.id} className="bg-white rounded-lg shadow-sm border p-5">
            <div className="flex items-start justify-between mb-3">
              <div className="flex items-center gap-2">
                <MapPin className="w-5 h-5 text-green-600" />
                <h3 className="font-semibold">{site.name}</h3>
              </div>
              <span className="px-2 py-1 text-xs bg-slate-100 rounded">{site.site_type}</span>
            </div>
            <div className="text-sm text-slate-500 space-y-1">
              <div>City: {site.city || '-'}</div>
              <div>LAN: {site.local_cidrs?.join(', ') || '-'}</div>
            </div>
            <button onClick={() => handleDelete(site.id)} className="text-sm text-red-500 hover:underline mt-3 flex items-center gap-1">
              <Trash2 className="w-3.5 h-3.5" /> Delete
            </button>
          </div>
        ))}
      </div>
      {sites.length === 0 && <div className="text-center text-slate-400 py-12">No sites yet</div>}
    </div>
  );
}
