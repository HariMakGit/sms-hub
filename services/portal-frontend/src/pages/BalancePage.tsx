import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import {
  Alert, Box, Button, Card, CardContent, CircularProgress,
  Dialog, DialogActions, DialogContent, DialogTitle,
  TextField, Typography,
} from '@mui/material';
import { getBalance, topUp } from '../api/billing';

const topUpSchema = z.object({
  amount: z.coerce.number().positive('Amount must be positive'),
});
type TopUpForm = z.infer<typeof topUpSchema>;

export default function BalancePage() {
  const qc = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [topUpError, setTopUpError] = useState('');

  const { data, isLoading } = useQuery({ queryKey: ['balance'], queryFn: getBalance });

  const mutation = useMutation({
    mutationFn: ({ amount }: TopUpForm) => topUp(amount, data?.currency ?? 'USD'),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['balance'] });
      setDialogOpen(false);
      reset();
    },
    onError: (e) => setTopUpError(e instanceof Error ? e.message : 'Top-up failed'),
  });

  const { register, handleSubmit, reset, formState: { errors } } = useForm<TopUpForm>({
    resolver: zodResolver(topUpSchema),
  });

  if (isLoading) return <Box sx={{ display: 'flex', justifyContent: 'center', mt: 8 }}><CircularProgress /></Box>;

  return (
    <Box>
      <Typography variant="h5" fontWeight={600} mb={3}>Balance</Typography>
      <Card sx={{ maxWidth: 360 }}>
        <CardContent>
          <Typography variant="body2" color="text.secondary">Available Balance</Typography>
          <Typography variant="h3" fontWeight={700} mt={1}>
            {data?.balance.toFixed(4)} {data?.currency}
          </Typography>
          {(data?.credit_limit ?? 0) > 0 && (
            <Typography variant="body2" color="text.secondary" mt={1}>
              Credit limit: {data?.credit_limit.toFixed(4)} {data?.currency}
            </Typography>
          )}
          <Button variant="contained" sx={{ mt: 3 }} onClick={() => setDialogOpen(true)}>
            Top Up
          </Button>
        </CardContent>
      </Card>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>Top Up Balance</DialogTitle>
        <Box component="form" onSubmit={handleSubmit((v) => mutation.mutate(v))}>
          <DialogContent>
            {topUpError && <Alert severity="error" sx={{ mb: 2 }}>{topUpError}</Alert>}
            <TextField
              label={`Amount (${data?.currency ?? 'USD'})`}
              fullWidth
              type="number"
              inputProps={{ step: '0.01', min: '0.01' }}
              {...register('amount')}
              error={!!errors.amount}
              helperText={errors.amount?.message}
            />
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setDialogOpen(false)}>Cancel</Button>
            <Button type="submit" variant="contained" disabled={mutation.isPending}>
              {mutation.isPending ? 'Processing…' : 'Confirm'}
            </Button>
          </DialogActions>
        </Box>
      </Dialog>
    </Box>
  );
}
