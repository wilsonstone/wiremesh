'use client';

import { useEffect, useState, useRef } from 'react';
import { useSearchParams } from 'next/navigation';
import { networksAPI } from '@/lib/api';
import ReactFlow, { Background, Controls, MiniMap, Node as FlowNode, Edge } from 'reactflow';
import 'reactflow/dist/style.css';

export default function TopologyPage() {
  const searchParams = useSearchParams();
  const networkId = searchParams.get('network');
  const [topology, setTopology] = useState<any>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (networkId) loadTopology();
    else setLoading(false);
  }, [networkId]);

  const loadTopology = async () => {
    try {
      const resp = await networksAPI.getTopology(networkId!);
      setTopology(resp.data);
    } catch (err) { console.error(err); }
    finally { setLoading(false); }
  };

  if (loading) return <div className="text-center text-slate-400 py-8">Loading topology...</div>;

  if (!networkId) {
    return (
      <div>
        <h1 className="text-2xl font-bold mb-6">Network Topology</h1>
        <div className="text-center text-slate-400 py-12">Select a network to view topology</div>
      </div>
    );
  }

  const nodes: FlowNode[] = (topology?.nodes || []).map((n: any, idx: number) => {
    const angle = (idx / (topology.nodes.length || 1)) * 2 * Math.PI;
    const radius = 200;
    return {
      id: n.id,
      position: { x: 400 + radius * Math.cos(angle), y: 300 + radius * Math.sin(angle) },
      data: {
        label: (
          <div className="text-center">
            <div className="font-medium text-xs">{n.name}</div>
            <div className={`text-xs mt-1 ${n.status === 'ONLINE' ? 'text-green-600' : 'text-red-500'}`}>{n.status}</div>
            {n.is_hub && <div className="text-xs text-blue-600 font-bold">HUB</div>}
          </div>
        ),
      },
      style: {
        background: n.is_hub ? '#dbeafe' : n.status === 'ONLINE' ? '#dcfce7' : '#fee2e2',
        border: `2px solid ${n.is_hub ? '#2563eb' : n.status === 'ONLINE' ? '#16a34a' : '#dc2626'}`,
        borderRadius: '8px',
        padding: '8px',
      },
    };
  });

  const edges: Edge[] = (topology?.edges || []).map((e: any) => ({
    id: e.id,
    source: e.source_node_id,
    target: e.target_node_id,
    animated: true,
    style: { stroke: e.connection_mode === 'RELAY' ? '#f59e0b' : '#3b82f6', strokeWidth: 2 },
  }));

  return (
    <div>
      <h1 className="text-2xl font-bold mb-6">Network Topology</h1>
      <div className="bg-white rounded-lg shadow-sm border border-slate-200 p-4" style={{ height: '600px' }}>
        <ReactFlow nodes={nodes} edges={edges} fitView>
          <Background />
          <Controls />
          <MiniMap />
        </ReactFlow>
      </div>
      <div className="flex items-center gap-4 mt-4 text-sm text-slate-600">
        <div className="flex items-center gap-2"><div className="w-3 h-3 rounded bg-blue-200 border-2 border-blue-600"></div>Hub Node</div>
        <div className="flex items-center gap-2"><div className="w-3 h-3 rounded bg-green-200 border-2 border-green-600"></div>Online Node</div>
        <div className="flex items-center gap-2"><div className="w-3 h-3 rounded bg-red-200 border-2 border-red-600"></div>Offline Node</div>
        <div className="flex items-center gap-2"><div className="w-8 h-0.5 bg-blue-500"></div>Direct</div>
        <div className="flex items-center gap-2"><div className="w-8 h-0.5 bg-amber-500"></div>Relay</div>
      </div>
    </div>
  );
}
