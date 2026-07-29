'use client';

import { useEffect, useState } from 'react';
import { dashboardAPI } from '@/lib/api';
import { Server, Network, MapPin, AlertCircle, Activity, ArrowDown, ArrowUp } from 'lucide-react';

export default function DashboardPage() {
  const [stats, setStats] = useState<any>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    loadStats();
    const interval = setInterval(loadStats, 30000);
    return () => clearInterval(interval);
  }, []);

  const loadStats = async () => {
    try {
      const resp = await dashboardAPI.getStats();
      setStats(resp.data);
    } catch (err) {
      console.error('Failed to load stats:', err);
    } finally {
      setLoading(false);
    }
  };

  if (loading) {
    return <div className="flex items-center justify-center h-64 text-slate-400">Loading...</div>;
  }

  const cards = [
    { label: 'Networks', value: stats?.network_count || 0, icon: Network, color: 'blue' },
    { label: 'Sites', value: stats?.site_count || 0, icon: MapPin, color: 'green' },
    { label: 'Online Nodes', value: stats?.online_nodes || 0, icon: Server, color: 'emerald' },
    { label: 'Offline Nodes', value: stats?.offline_nodes || 0, icon: Server, color: 'red' },
    { label: 'Error Nodes', value: stats?.error_nodes || 0, icon: AlertCircle, color: 'orange' },
    { label: 'Active Peers', value: stats?.active_peers || 0, icon: Activity, color: 'purple' },
  ];

  const colorClasses: Record<string, string> = {
    blue: 'bg-blue-50 text-blue-600 border-blue-200',
    green: 'bg-green-50 text-green-600 border-green-200',
    emerald: 'bg-emerald-50 text-emerald-600 border-emerald-200',
    red: 'bg-red-50 text-red-600 border-red-200',
    orange: 'bg-orange-50 text-orange-600 border-orange-200',
    purple: 'bg-purple-50 text-purple-600 border-purple-200',
  };

  return (
    <div>
      <h1 className="text-2xl font-bold text-slate-800 mb-6">Dashboard</h1>

      {/* Stats Cards */}
      <div className="grid grid-cols-1 md:grid-cols-3 lg:grid-cols-6 gap-4 mb-8">
        {cards.map((card) => {
          const Icon = card.icon;
          return (
            <div key={card.label} className={`rounded-lg border p-4 ${colorClasses[card.color]}`}>
              <div className="flex items-center justify-between mb-2">
                <Icon className="w-5 h-5" />
              </div>
              <div className="text-3xl font-bold">{card.value}</div>
              <div className="text-sm opacity-75">{card.label}</div>
            </div>
          );
        })}
      </div>

      {/* Recent Alerts */}
      <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-6">
        <h2 className="text-lg font-semibold text-slate-800 mb-4">Recent Alerts</h2>
        {stats?.recent_alerts && stats.recent_alerts.length > 0 ? (
          <div className="space-y-2">
            {stats.recent_alerts.map((alert: any) => (
              <div
                key={alert.id}
                className={`flex items-center justify-between p-3 rounded border-l-4 ${
                  alert.severity === 'critical'
                    ? 'border-red-500 bg-red-50'
                    : alert.severity === 'warning'
                    ? 'border-yellow-500 bg-yellow-50'
                    : 'border-blue-500 bg-blue-50'
                }`}
              >
                <div>
                  <div className="font-medium text-slate-800">{alert.title}</div>
                  <div className="text-sm text-slate-500">{alert.message}</div>
                </div>
                <span className="text-xs text-slate-400">{alert.fired_at}</span>
              </div>
            ))}
          </div>
        ) : (
          <div className="text-center text-slate-400 py-8">No recent alerts</div>
        )}
      </div>
    </div>
  );
}
