'use client';

import { useEffect, useState } from 'react';
import api from '@/lib/api';
import { Settings as SettingsIcon, Save, Plus, Trash2, Bell, Globe, Shield } from 'lucide-react';

export default function SettingsPage() {
  const [tab, setTab] = useState('general');
  const [settings, setSettings] = useState<any>({});
  const [channels, setChannels] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [showChannel, setShowChannel] = useState(false);
  const [channelForm, setChannelForm] = useState({ name: '', type: 'webhook', config: '' });

  useEffect(() => { loadAll(); }, []);

  const loadAll = async () => {
    try {
      const [settingsResp, channelsResp] = await Promise.all([
        api.get('/settings'),
        api.get('/notification-channels'),
      ]);
      const settingsMap: any = {};
      (settingsResp.data.data || []).forEach((s: any) => { settingsMap[s.key] = s.value; });
      setSettings(settingsMap);
      setChannels(channelsResp.data.data || []);
    } catch (err) { console.error(err); }
    finally { setLoading(false); }
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await api.put('/settings', { settings });
      setSaved(true);
      setTimeout(() => setSaved(false), 2000);
    } catch (err: any) { alert(err.response?.data?.error || 'Failed to save'); }
    finally { setSaving(false); }
  };

  const handleCreateChannel = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      let configObj = {};
      try { configObj = JSON.parse(channelForm.config || '{}'); } catch {}
      await api.post('/notification-channels', { name: channelForm.name, type: channelForm.type, config: configObj });
      setShowChannel(false);
      setChannelForm({ name: '', type: 'webhook', config: '' });
      loadAll();
    } catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const handleDeleteChannel = async (id: string) => {
    if (!confirm('Delete this notification channel?')) return;
    try { await api.delete(`/notification-channels/${id}`); loadAll(); }
    catch (err: any) { alert(err.response?.data?.error || 'Failed'); }
  };

  const tabs = [
    { id: 'general', label: 'General', icon: Globe },
    { id: 'security', label: 'Security', icon: Shield },
    { id: 'notifications', label: 'Notifications', icon: Bell },
  ];

  if (loading) return <div className="text-center text-slate-400 py-8">Loading...</div>;

  return (
    <div>
      <div className="flex justify-between items-center mb-6">
        <h1 className="text-2xl font-bold text-slate-800">Settings</h1>
        {tab !== 'notifications' && (
          <button
            onClick={handleSave}
            disabled={saving}
            className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-50"
          >
            <Save className="w-4 h-4" />
            {saving ? 'Saving...' : saved ? 'Saved!' : 'Save Changes'}
          </button>
        )}
      </div>

      {/* Tabs */}
      <div className="flex gap-1 mb-6 border-b border-slate-200">
        {tabs.map(t => {
          const Icon = t.icon;
          return (
            <button
              key={t.id}
              onClick={() => setTab(t.id)}
              className={`flex items-center gap-2 px-4 py-2 text-sm font-medium border-b-2 transition ${
                tab === t.id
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

      {/* General */}
      {tab === 'general' && (
        <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6 space-y-4">
          <div>
            <label className="block text-sm font-medium mb-1">Organization Name</label>
            <input
              value={settings.organization_name || ''}
              onChange={e => setSettings({ ...settings, organization_name: e.target.value })}
              className="w-full px-3 py-2 border border-slate-300 rounded-md"
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">Default Network CIDR</label>
            <input
              value={settings.default_network_cidr || ''}
              onChange={e => setSettings({ ...settings, default_network_cidr: e.target.value })}
              placeholder="10.0.0.0/24"
              className="w-full px-3 py-2 border border-slate-300 rounded-md font-mono text-sm"
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">Heartbeat Timeout (seconds)</label>
            <input
              type="number"
              value={settings.heartbeat_timeout || 120}
              onChange={e => setSettings({ ...settings, heartbeat_timeout: parseInt(e.target.value) })}
              className="w-full px-3 py-2 border border-slate-300 rounded-md"
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">Config Poll Interval (seconds)</label>
            <input
              type="number"
              value={settings.config_poll_interval || 30}
              onChange={e => setSettings({ ...settings, config_poll_interval: parseInt(e.target.value) })}
              className="w-full px-3 py-2 border border-slate-300 rounded-md"
            />
          </div>
        </div>
      )}

      {/* Security */}
      {tab === 'security' && (
        <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6 space-y-4">
          <div>
            <label className="block text-sm font-medium mb-1">JWT Access Token TTL (minutes)</label>
            <input
              type="number"
              value={settings.jwt_access_ttl || 30}
              onChange={e => setSettings({ ...settings, jwt_access_ttl: parseInt(e.target.value) })}
              className="w-full px-3 py-2 border border-slate-300 rounded-md"
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">JWT Refresh Token TTL (hours)</label>
            <input
              type="number"
              value={settings.jwt_refresh_ttl || 24}
              onChange={e => setSettings({ ...settings, jwt_refresh_ttl: parseInt(e.target.value) })}
              className="w-full px-3 py-2 border border-slate-300 rounded-md"
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">Enrollment Token TTL (minutes)</label>
            <input
              type="number"
              value={settings.enrollment_ttl || 60}
              onChange={e => setSettings({ ...settings, enrollment_ttl: parseInt(e.target.value) })}
              className="w-full px-3 py-2 border border-slate-300 rounded-md"
            />
          </div>
          <div className="flex items-center gap-2 pt-2">
            <input
              type="checkbox"
              id="force_mfa"
              checked={settings.force_mfa === 'true'}
              onChange={e => setSettings({ ...settings, force_mfa: e.target.checked ? 'true' : 'false' })}
              className="rounded"
            />
            <label htmlFor="force_mfa" className="text-sm">Require MFA for all users</label>
          </div>
          <div className="flex items-center gap-2">
            <input
              type="checkbox"
              id="audit_log"
              checked={settings.audit_log_enabled !== 'false'}
              onChange={e => setSettings({ ...settings, audit_log_enabled: e.target.checked ? 'true' : 'false' })}
              className="rounded"
            />
            <label htmlFor="audit_log" className="text-sm">Enable audit logging</label>
          </div>
        </div>
      )}

      {/* Notifications */}
      {tab === 'notifications' && (
        <div>
          <div className="mb-4">
            <button
              onClick={() => setShowChannel(!showChannel)}
              className="flex items-center gap-2 px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700"
            >
              <Plus className="w-4 h-4" /> Add Channel
            </button>
          </div>

          {showChannel && (
            <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6 mb-4">
              <h2 className="text-lg font-semibold mb-4">Add Notification Channel</h2>
              <form onSubmit={handleCreateChannel} className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-medium mb-1">Name</label>
                  <input
                    value={channelForm.name}
                    onChange={e => setChannelForm({ ...channelForm, name: e.target.value })}
                    className="w-full px-3 py-2 border rounded"
                    required
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium mb-1">Type</label>
                  <select
                    value={channelForm.type}
                    onChange={e => setChannelForm({ ...channelForm, type: e.target.value })}
                    className="w-full px-3 py-2 border rounded"
                  >
                    <option value="webhook">Webhook</option>
                    <option value="email">Email</option>
                    <option value="telegram">Telegram</option>
                  </select>
                </div>
                <div className="col-span-2">
                  <label className="block text-sm font-medium mb-1">Config (JSON)</label>
                  <textarea
                    value={channelForm.config}
                    onChange={e => setChannelForm({ ...channelForm, config: e.target.value })}
                    placeholder='{"url": "https://hooks.example.com/..."}'
                    rows={4}
                    className="w-full px-3 py-2 border rounded font-mono text-sm"
                  />
                </div>
                <div className="col-span-2 flex gap-2">
                  <button type="submit" className="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700">Create</button>
                  <button type="button" onClick={() => setShowChannel(false)} className="px-4 py-2 bg-slate-200 rounded">Cancel</button>
                </div>
              </form>
            </div>
          )}

          <div className="space-y-3">
            {channels.map(ch => (
              <div key={ch.id} className="bg-white rounded-lg shadow-sm border border-slate-200 p-4 flex items-center justify-between">
                <div>
                  <div className="flex items-center gap-2">
                    <span className={`px-2 py-0.5 text-xs rounded ${ch.type === 'webhook' ? 'bg-blue-100 text-blue-700' : ch.type === 'email' ? 'bg-green-100 text-green-700' : 'bg-purple-100 text-purple-700'}`}>
                      {ch.type}
                    </span>
                    <h3 className="font-semibold text-slate-800">{ch.name}</h3>
                  </div>
                  <div className="text-xs text-slate-400 mt-1 flex items-center gap-3">
                    <span>Enabled: {ch.enabled ? 'Yes' : 'No'}</span>
                    <span>Alerts: {ch.success_count || 0} sent</span>
                  </div>
                </div>
                <button onClick={() => handleDeleteChannel(ch.id)} className="text-slate-400 hover:text-red-600">
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
            {channels.length === 0 && (
              <div className="text-center text-slate-400 py-12">
                <Bell className="w-12 h-12 mx-auto mb-2 opacity-30" />
                No notification channels configured
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
