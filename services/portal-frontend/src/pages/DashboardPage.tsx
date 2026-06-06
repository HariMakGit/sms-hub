import {
  Alert,
  Box,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Select,
  Typography,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { format } from 'date-fns';
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { getCarrierStats, getSummary, getTraffic, TrafficBucket } from '../api/analytics';
import { useAuthStore } from '../store/authStore';
import { useState } from 'react';

const BUCKETS: { value: TrafficBucket; label: string; ms: number }[] = [
  { value: 'hour', label: 'Last 24 hours', ms: 24 * 3600 * 1000 },
  { value: 'day',  label: 'Last 7 days',  ms: 7 * 24 * 3600 * 1000 },
  { value: 'week', label: 'Last 4 weeks', ms: 28 * 24 * 3600 * 1000 },
];

function StatCard({
  label,
  value,
  color,
}: {
  label: string;
  value: string | number;
  color?: string;
}) {
  return (
    <Card variant="outlined">
      <CardContent>
        <Typography variant="body2" color="text.secondary" gutterBottom>
          {label}
        </Typography>
        <Typography variant="h4" fontWeight={700} color={color}>
          {value}
        </Typography>
      </CardContent>
    </Card>
  );
}

export default function DashboardPage() {
  const tenantId = useAuthStore((s) => s.tenantId) ?? '';
  const [bucket, setBucket] = useState<TrafficBucket>('hour');
  const bucketDef = BUCKETS.find((b) => b.value === bucket)!;
  const now = Date.now();
  const fromMs = now - bucketDef.ms;

  const summary = useQuery({
    queryKey: ['analytics-summary', tenantId, bucket],
    queryFn: () => getSummary(tenantId, fromMs, now),
    retry: false,
    staleTime: 30_000,
  });

  const traffic = useQuery({
    queryKey: ['analytics-traffic', tenantId, bucket],
    queryFn: () => getTraffic(tenantId, bucket, fromMs, now),
    retry: false,
    staleTime: 30_000,
  });

  const carriers = useQuery({
    queryKey: ['analytics-carriers', tenantId, bucket],
    queryFn: () => getCarrierStats(tenantId, fromMs, now),
    retry: false,
    staleTime: 30_000,
  });

  const analyticsDown = summary.isError && traffic.isError;

  const chartData = (traffic.data ?? []).map((p) => ({
    time: format(new Date(p.bucket_start_ms), bucket === 'hour' ? 'HH:mm' : 'MMM dd'),
    Total: p.count,
    Delivered: p.delivered,
    Failed: p.failed,
  }));

  return (
    <Box>
      <Box display="flex" alignItems="center" justifyContent="space-between" mb={3}>
        <Typography variant="h5" fontWeight={600}>
          Dashboard
        </Typography>
        <FormControl size="small" sx={{ minWidth: 160 }}>
          <InputLabel>Period</InputLabel>
          <Select
            value={bucket}
            label="Period"
            onChange={(e) => setBucket(e.target.value as TrafficBucket)}
          >
            {BUCKETS.map((b) => (
              <MenuItem key={b.value} value={b.value}>
                {b.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Box>

      {analyticsDown && (
        <Alert severity="warning" sx={{ mb: 2 }}>
          Analytics service is not reachable. Start the <code>billing</code> profile to enable
          live stats: <code>docker compose --profile billing up -d</code>
        </Alert>
      )}

      {/* Stat cards */}
      <Grid container spacing={2} mb={3}>
        {summary.isLoading ? (
          <Grid item xs={12} display="flex" justifyContent="center" py={4}>
            <CircularProgress />
          </Grid>
        ) : summary.data ? (
          <>
            <Grid item xs={6} sm={3}>
              <StatCard label="Total" value={summary.data.total.toLocaleString()} />
            </Grid>
            <Grid item xs={6} sm={3}>
              <StatCard
                label="Delivered"
                value={summary.data.delivered.toLocaleString()}
                color="success.main"
              />
            </Grid>
            <Grid item xs={6} sm={3}>
              <StatCard
                label="Failed"
                value={summary.data.failed.toLocaleString()}
                color="error.main"
              />
            </Grid>
            <Grid item xs={6} sm={3}>
              <StatCard
                label="Delivery Rate"
                value={`${summary.data.delivery_rate.toFixed(1)}%`}
                color={summary.data.delivery_rate >= 95 ? 'success.main' : 'warning.main'}
              />
            </Grid>
          </>
        ) : null}
      </Grid>

      {/* Traffic chart */}
      <Card variant="outlined" sx={{ mb: 3 }}>
        <CardContent>
          <Typography variant="subtitle1" fontWeight={600} mb={2}>
            Message Traffic
          </Typography>
          {traffic.isLoading ? (
            <Box display="flex" justifyContent="center" py={6}>
              <CircularProgress />
            </Box>
          ) : chartData.length > 0 ? (
            <ResponsiveContainer width="100%" height={260}>
              <LineChart data={chartData} margin={{ top: 4, right: 16, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#f0f0f0" />
                <XAxis dataKey="time" tick={{ fontSize: 12 }} />
                <YAxis tick={{ fontSize: 12 }} />
                <Tooltip />
                <Legend />
                <Line
                  type="monotone"
                  dataKey="Total"
                  stroke="#1976d2"
                  strokeWidth={2}
                  dot={false}
                />
                <Line
                  type="monotone"
                  dataKey="Delivered"
                  stroke="#2e7d32"
                  strokeWidth={2}
                  dot={false}
                />
                <Line
                  type="monotone"
                  dataKey="Failed"
                  stroke="#d32f2f"
                  strokeWidth={2}
                  dot={false}
                />
              </LineChart>
            </ResponsiveContainer>
          ) : (
            <Box py={4} textAlign="center" color="text.secondary">
              No traffic data for the selected period.
            </Box>
          )}
        </CardContent>
      </Card>

      {/* Carrier breakdown */}
      {carriers.data && carriers.data.length > 0 && (
        <Card variant="outlined">
          <CardContent>
            <Typography variant="subtitle1" fontWeight={600} mb={2}>
              Carrier Breakdown
            </Typography>
            <Box display="flex" flexWrap="wrap" gap={1}>
              {carriers.data.map((c) => (
                <Chip
                  key={c.carrier_id}
                  label={`${c.carrier_id}: ${c.count.toLocaleString()} msgs`}
                  variant="outlined"
                  size="small"
                />
              ))}
            </Box>
          </CardContent>
        </Card>
      )}
    </Box>
  );
}
