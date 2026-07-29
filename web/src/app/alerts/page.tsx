'use client';

import { useEffect, useState } from 'react';
import { alertsAPI } from '@/lib/api';
import { Bell, CheckCircle } from 'lucide-react';

export default function AlertsPage() {
  const [alerts, setAlerts] = useState<any[]>([]);

  useEffect(() => { loadAlerts(); }, []);

  const loadAlerts = async () => {
    try { const resp = await alertsAPI.list(); setAlerts(resp.data.data || []); } catch {}
  };

  const handleAck = async (id: string) => {
    try { await alertsAPI.acknowledge(id); loadAlerts(); } catch {}
  };

  const severityColors: Record<string, string> = {
    critical: 'border-red-500 bg-red-50', warning: 'border-yellow-500 bg-yellow-50',
    info: 'border-blue-500 bg-blue-50',
  };

  return (
    <div>
      <h1 className="text-2xl font-bold mb-6">Alerts</h1>
      <div className="space-y-3">
        {alerts.map(alert => (
          <div key={alert.id} className={`rounded-lg border-l-4 p-4 ${severityColors[alert.severity] || 'border-slate-300 bg-slate-50'}`}>
            <div className="flex items-start justify-between">
              <div>
                <div className="flex items-center gap-2">
                  <Bell className="w-4 h-4" />
                  <h3 className="font-semibold">{alert.title}</h3>
                  <span className={`px-2 py-0.5 text-xs rounded ${alert.severity === 'critical' ? 'bg-red-200' : 'bg-yellow-200'}`}>{alert.severity}</span>
                </div>
                <p className="text-sm text-slate-600 mt-1">{alert.message}</p>
                <p className="text-xs text-slate-400 mt-1">{alert.fired_at}</p>
              </div>
              <button onClick={() => handleAck(alert.id)} className="flex items-center gap-1 text-sm text-slate-600 hover:text-green-600">
                <CheckCircle className="w-4 h-4" /> Acknowledge
              </button>
            </div>
          </div>
        ))}
        {alerts.length === 0 && <div className="text-center text-slate-400 py-12">No active alerts</div>}
      </div>
    </div>
  );
}
