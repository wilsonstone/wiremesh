import axios from 'axios';

const API_BASE = '/api/v1';

const api = axios.create({
  baseURL: API_BASE,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// Request interceptor - add auth token
api.interceptors.request.use((config) => {
  if (typeof window !== 'undefined') {
    const token = localStorage.getItem('access_token');
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  }
  return config;
});

// Response interceptor - handle auth errors
api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401 && typeof window !== 'undefined') {
      // Redirect to login
      localStorage.removeItem('access_token');
      localStorage.removeItem('refresh_token');
      if (!window.location.pathname.includes('/login')) {
        window.location.href = '/login';
      }
    }
    return Promise.reject(error);
  }
);

export default api;

// Auth API
export const authAPI = {
  login: (email: string, password: string) =>
    api.post('/auth/login', { email, password }),
  refresh: (refreshToken: string) =>
    api.post('/auth/refresh', { refresh_token: refreshToken }),
  me: () => api.get('/auth/me'),
  logout: () => api.post('/auth/logout'),
};

// Dashboard API
export const dashboardAPI = {
  getStats: () => api.get('/dashboard/stats'),
};

// Networks API
export const networksAPI = {
  list: () => api.get('/networks'),
  get: (id: string) => api.get(`/networks/${id}`),
  create: (data: any) => api.post('/networks', data),
  update: (id: string, data: any) => api.patch(`/networks/${id}`, data),
  delete: (id: string) => api.delete(`/networks/${id}`),
  getTopology: (id: string) => api.get(`/networks/${id}/topology`),
};

// Sites API
export const sitesAPI = {
  list: (networkId?: string) =>
    api.get('/sites', { params: networkId ? { network_id: networkId } : {} }),
  get: (id: string) => api.get(`/sites/${id}`),
  create: (data: any) => api.post('/sites', data),
  delete: (id: string) => api.delete(`/sites/${id}`),
};

// Nodes API
export const nodesAPI = {
  list: (params?: any) => api.get('/nodes', { params }),
  get: (id: string) => api.get(`/nodes/${id}`),
  create: (data: any) => api.post('/nodes', data),
  delete: (id: string) => api.delete(`/nodes/${id}`),
  disable: (id: string) => api.post(`/nodes/${id}/disable`),
  rotateToken: (id: string) => api.post(`/nodes/${id}/rotate-token`),
  generateEnrollment: (id: string) => api.post(`/nodes/${id}/generate-enrollment`),
  getMetrics: (id: string) => api.get(`/nodes/${id}/metrics`),
  getConfig: (id: string) => api.get(`/nodes/${id}/config`),
};

// Routes API
export const routesAPI = {
  list: (networkId?: string) =>
    api.get('/routes', { params: networkId ? { network_id: networkId } : {} }),
  create: (data: any) => api.post('/routes', data),
  delete: (id: string) => api.delete(`/routes/${id}`),
};

// ACL API
export const aclAPI = {
  list: (networkId?: string) =>
    api.get('/acl-policies', { params: networkId ? { network_id: networkId } : {} }),
  create: (data: any) => api.post('/acl-policies', data),
  delete: (id: string) => api.delete(`/acl-policies/${id}`),
  validate: (data: any) => api.post('/acl-policies/validate', data),
};

// Alerts API
export const alertsAPI = {
  list: (status?: string) =>
    api.get('/alerts', { params: status ? { status } : {} }),
  acknowledge: (id: string) => api.post(`/alerts/${id}/acknowledge`),
};

// Audit API
export const auditAPI = {
  list: (limit?: number) =>
    api.get('/audit-logs', { params: limit ? { limit } : {} }),
};

// Settings API
export const settingsAPI = {
  list: () => api.get('/settings'),
  update: (settings: Record<string, any>) => api.put('/settings', { settings }),
};

// Notification Channels API
export const channelsAPI = {
  list: () => api.get('/notification-channels'),
  create: (data: any) => api.post('/notification-channels', data),
  delete: (id: string) => api.delete(`/notification-channels/${id}`),
  test: (id: string) => api.post(`/notification-channels/${id}/test`),
};

// Enrollment API
export const enrollmentAPI = {
  createToken: (data: any) => api.post('/enrollment-tokens', data),
  listTokens: () => api.get('/enrollment-tokens'),
  revokeToken: (id: string) => api.delete(`/enrollment-tokens/${id}`),
};
