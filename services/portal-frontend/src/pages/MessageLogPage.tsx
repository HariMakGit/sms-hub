import {
  Box,
  Chip,
  CircularProgress,
  FormControl,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  TextField,
  Typography,
} from '@mui/material';
import SearchIcon from '@mui/icons-material/Search';
import { useQuery } from '@tanstack/react-query';
import { format } from 'date-fns';
import { useState } from 'react';
import { getBillingRecords } from '../api/billing';

type StatusFilter = 'ALL' | 'DELIVRD' | 'UNDELIV' | 'SUBMITTED' | 'EXPIRED';

const STATUS_COLORS: Record<string, 'success' | 'error' | 'warning' | 'default' | 'info'> = {
  DELIVRD:   'success',
  UNDELIV:   'error',
  EXPIRED:   'warning',
  SUBMITTED: 'info',
};

export default function MessageLogPage() {
  const [page, setPage]           = useState(0);
  const [rowsPerPage, setRPP]     = useState(20);
  const [statusFilter, setStatus] = useState<StatusFilter>('ALL');
  const [search, setSearch]       = useState('');

  const { data, isLoading } = useQuery({
    queryKey: ['billing-records', page, rowsPerPage],
    queryFn: () => getBillingRecords(page + 1, rowsPerPage),
    staleTime: 15_000,
  });

  const rows = (data?.items ?? []).filter((r) => {
    if (statusFilter !== 'ALL' && r.status !== statusFilter) return false;
    if (search) {
      const q = search.toLowerCase();
      return (
        r.destination_addr.includes(q) ||
        r.source_addr.toLowerCase().includes(q) ||
        r.message_uuid.toLowerCase().includes(q)
      );
    }
    return true;
  });

  return (
    <Box>
      <Typography variant="h5" fontWeight={600} mb={3}>
        Message Log
      </Typography>

      {/* Filters */}
      <Stack direction="row" spacing={2} mb={2} flexWrap="wrap">
        <TextField
          size="small"
          placeholder="Search destination, sender, UUID…"
          value={search}
          onChange={(e) => { setSearch(e.target.value); setPage(0); }}
          InputProps={{ startAdornment: <SearchIcon fontSize="small" sx={{ mr: 0.5, color: 'text.secondary' }} /> }}
          sx={{ minWidth: 280 }}
        />
        <FormControl size="small" sx={{ minWidth: 140 }}>
          <InputLabel>Status</InputLabel>
          <Select
            value={statusFilter}
            label="Status"
            onChange={(e) => { setStatus(e.target.value as StatusFilter); setPage(0); }}
          >
            {(['ALL', 'DELIVRD', 'UNDELIV', 'SUBMITTED', 'EXPIRED'] as StatusFilter[]).map((s) => (
              <MenuItem key={s} value={s}>{s}</MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>

      <Paper variant="outlined">
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Destination</TableCell>
                <TableCell>Sender</TableCell>
                <TableCell>Status</TableCell>
                <TableCell>Carrier</TableCell>
                <TableCell align="right">Rate</TableCell>
                <TableCell>Submitted</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {isLoading ? (
                <TableRow>
                  <TableCell colSpan={6} align="center" sx={{ py: 4 }}>
                    <CircularProgress size={24} />
                  </TableCell>
                </TableRow>
              ) : rows.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={6} align="center" sx={{ py: 4, color: 'text.secondary' }}>
                    No messages found.
                  </TableCell>
                </TableRow>
              ) : (
                rows.map((r) => (
                  <TableRow key={r.id} hover>
                    <TableCell sx={{ fontFamily: 'monospace' }}>{r.destination_addr}</TableCell>
                    <TableCell>{r.source_addr}</TableCell>
                    <TableCell>
                      <Chip
                        label={r.status}
                        size="small"
                        color={STATUS_COLORS[r.status] ?? 'default'}
                        variant="outlined"
                      />
                    </TableCell>
                    <TableCell>{r.carrier_id ?? '—'}</TableCell>
                    <TableCell align="right" sx={{ fontFamily: 'monospace' }}>
                      {r.rate != null ? `${r.rate} ${r.currency}` : '—'}
                    </TableCell>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      {format(new Date(r.created_at), 'dd MMM HH:mm:ss')}
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </TableContainer>
        <TablePagination
          component="div"
          count={data?.total ?? 0}
          page={page}
          rowsPerPage={rowsPerPage}
          rowsPerPageOptions={[10, 20, 50]}
          onPageChange={(_, p) => setPage(p)}
          onRowsPerPageChange={(e) => { setRPP(+e.target.value); setPage(0); }}
        />
      </Paper>
    </Box>
  );
}
