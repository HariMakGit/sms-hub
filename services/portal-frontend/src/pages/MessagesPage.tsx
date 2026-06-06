import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  Box, Chip, CircularProgress, Paper, Table, TableBody, TableCell,
  TableContainer, TableHead, TablePagination, TableRow, Typography,
} from '@mui/material';
import { getBillingRecords } from '../api/billing';

const STATUS_COLOR: Record<string, 'success' | 'error' | 'warning' | 'default'> = {
  DELIVRD: 'success',
  UNDELIV: 'error',
  EXPIRED: 'warning',
};

export default function MessagesPage() {
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(20);

  const { data, isLoading, error } = useQuery({
    queryKey: ['billing-records', page, rowsPerPage],
    queryFn: () => getBillingRecords(page + 1, rowsPerPage),
  });

  if (isLoading) return <Box sx={{ display: 'flex', justifyContent: 'center', mt: 8 }}><CircularProgress /></Box>;
  if (error) return <Typography color="error">Failed to load messages.</Typography>;

  return (
    <Box>
      <Typography variant="h5" fontWeight={600} mb={3}>Messages</Typography>
      <TableContainer component={Paper}>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>From</TableCell>
              <TableCell>To</TableCell>
              <TableCell>Status</TableCell>
              <TableCell>Rate</TableCell>
              <TableCell>Date</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {data?.items.map((row) => (
              <TableRow key={row.id} hover>
                <TableCell>{row.source_addr}</TableCell>
                <TableCell>{row.destination_addr}</TableCell>
                <TableCell>
                  <Chip
                    label={row.status}
                    size="small"
                    color={STATUS_COLOR[row.status] ?? 'default'}
                  />
                </TableCell>
                <TableCell>{row.rate.toFixed(4)} {row.currency}</TableCell>
                <TableCell>{new Date(row.created_at).toLocaleString()}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <TablePagination
          component="div"
          count={data?.total ?? 0}
          page={page}
          onPageChange={(_, p) => setPage(p)}
          rowsPerPage={rowsPerPage}
          rowsPerPageOptions={[10, 20, 50]}
          onRowsPerPageChange={(e) => { setRowsPerPage(parseInt(e.target.value)); setPage(0); }}
        />
      </TableContainer>
    </Box>
  );
}
