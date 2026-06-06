import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import {
  Alert, Box, Button, Chip, Dialog, DialogActions, DialogContent,
  DialogTitle, IconButton, Paper, Table, TableBody, TableCell,
  TableContainer, TableHead, TableRow, TextField, Tooltip, Typography,
} from '@mui/material';
import DeleteIcon from '@mui/icons-material/Delete';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import { getApiKeys, createApiKey, revokeApiKey } from '../api/auth';

const createSchema = z.object({
  name: z.string().min(1, 'Name is required'),
  scopes: z.string().min(1, 'Scopes are required'),
});
type CreateForm = z.infer<typeof createSchema>;

export default function ApiKeysPage() {
  const qc = useQueryClient();
  const [createOpen, setCreateOpen] = useState(false);
  const [createError, setCreateError] = useState('');
  const [rawKey, setRawKey] = useState('');
  const [copied, setCopied] = useState(false);

  const { data: keys = [], isLoading } = useQuery({
    queryKey: ['api-keys'],
    queryFn: getApiKeys,
  });

  const createMutation = useMutation({
    mutationFn: ({ name, scopes }: CreateForm) => createApiKey(name, scopes),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ['api-keys'] });
      setRawKey(res.raw_key);
      reset();
      setCreateOpen(false);
    },
    onError: (e) => setCreateError(e instanceof Error ? e.message : 'Failed to create key'),
  });

  const revokeMutation = useMutation({
    mutationFn: revokeApiKey,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['api-keys'] }),
  });

  const { register, handleSubmit, reset, formState: { errors } } = useForm<CreateForm>({
    resolver: zodResolver(createSchema),
    defaultValues: { scopes: 'send:sms' },
  });

  const handleCopy = () => {
    navigator.clipboard.writeText(rawKey);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <Box>
      <Box sx={{ display: 'flex', alignItems: 'center', mb: 3 }}>
        <Typography variant="h5" fontWeight={600} sx={{ flexGrow: 1 }}>API Keys</Typography>
        <Button variant="contained" onClick={() => { setCreateOpen(true); setCreateError(''); }}>
          New Key
        </Button>
      </Box>

      {rawKey && (
        <Alert
          severity="success"
          sx={{ mb: 3 }}
          action={
            <Button size="small" startIcon={<ContentCopyIcon />} onClick={handleCopy}>
              {copied ? 'Copied!' : 'Copy'}
            </Button>
          }
        >
          <strong>Save this key now — it won't be shown again:</strong>
          <Box component="code" sx={{ display: 'block', mt: 0.5, wordBreak: 'break-all' }}>
            {rawKey}
          </Box>
        </Alert>
      )}

      <TableContainer component={Paper}>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Scopes</TableCell>
              <TableCell>Status</TableCell>
              <TableCell>Last Used</TableCell>
              <TableCell>Created</TableCell>
              <TableCell />
            </TableRow>
          </TableHead>
          <TableBody>
            {isLoading ? (
              <TableRow><TableCell colSpan={6} align="center">Loading…</TableCell></TableRow>
            ) : keys.map((key) => (
              <TableRow key={key.id} hover>
                <TableCell>{key.name}</TableCell>
                <TableCell>{key.scopes}</TableCell>
                <TableCell>
                  <Chip label={key.active ? 'Active' : 'Revoked'} size="small" color={key.active ? 'success' : 'default'} />
                </TableCell>
                <TableCell>{key.last_used_at ? new Date(key.last_used_at).toLocaleDateString() : '—'}</TableCell>
                <TableCell>{new Date(key.created_at).toLocaleDateString()}</TableCell>
                <TableCell padding="none">
                  {key.active && (
                    <Tooltip title="Revoke">
                      <IconButton size="small" color="error" onClick={() => revokeMutation.mutate(key.id)}>
                        <DeleteIcon fontSize="small" />
                      </IconButton>
                    </Tooltip>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>

      <Dialog open={createOpen} onClose={() => setCreateOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>Create API Key</DialogTitle>
        <Box component="form" onSubmit={handleSubmit((v) => createMutation.mutate(v))}>
          <DialogContent>
            {createError && <Alert severity="error" sx={{ mb: 2 }}>{createError}</Alert>}
            <TextField
              label="Name"
              fullWidth
              margin="normal"
              {...register('name')}
              error={!!errors.name}
              helperText={errors.name?.message}
            />
            <TextField
              label="Scopes (space-separated)"
              fullWidth
              margin="normal"
              {...register('scopes')}
              error={!!errors.scopes}
              helperText={errors.scopes?.message ?? 'e.g. send:sms query:dlr'}
            />
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button type="submit" variant="contained" disabled={createMutation.isPending}>
              {createMutation.isPending ? 'Creating…' : 'Create'}
            </Button>
          </DialogActions>
        </Box>
      </Dialog>
    </Box>
  );
}
