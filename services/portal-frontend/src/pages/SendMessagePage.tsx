import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Divider,
  Stack,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material';
import SendIcon from '@mui/icons-material/Send';
import UploadFileIcon from '@mui/icons-material/UploadFile';
import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { sendBatch, sendMessage, SendResult } from '../api/messages';

const schema = z.object({
  to:   z.string().min(1, 'Destination required').regex(/^\+?[0-9]{7,15}$/, 'Invalid number format'),
  from: z.string().min(1, 'Sender ID required').max(11, 'Max 11 chars'),
  text: z.string().min(1, 'Message text required').max(1600, 'Max 1600 chars'),
});
type FormValues = z.infer<typeof schema>;

function SingleTab() {
  const {
    register,
    handleSubmit,
    formState: { errors },
    reset,
  } = useForm<FormValues>({ resolver: zodResolver(schema) });

  const [result, setResult] = useState<SendResult | null>(null);

  const mutation = useMutation({
    mutationFn: sendMessage,
    onSuccess: (data) => {
      setResult(data);
      reset();
    },
  });

  const onSubmit = (values: FormValues) => {
    setResult(null);
    mutation.mutate(values);
  };

  return (
    <Box component="form" onSubmit={handleSubmit(onSubmit)} mt={2}>
      <Stack spacing={2} maxWidth={480}>
        <TextField
          label="To (destination number)"
          placeholder="+66812345678"
          {...register('to')}
          error={!!errors.to}
          helperText={errors.to?.message}
          fullWidth
        />
        <TextField
          label="From (sender ID)"
          placeholder="MySender"
          {...register('from')}
          error={!!errors.from}
          helperText={errors.from?.message ?? 'Up to 11 alphanumeric characters'}
          fullWidth
        />
        <TextField
          label="Message text"
          multiline
          minRows={3}
          {...register('text')}
          error={!!errors.text}
          helperText={errors.text?.message}
          fullWidth
        />
        <Button
          type="submit"
          variant="contained"
          startIcon={mutation.isPending ? <CircularProgress size={16} color="inherit" /> : <SendIcon />}
          disabled={mutation.isPending}
          sx={{ alignSelf: 'flex-start' }}
        >
          {mutation.isPending ? 'Sending…' : 'Send Message'}
        </Button>

        {mutation.isError && (
          <Alert severity="error">{(mutation.error as Error).message}</Alert>
        )}

        {result && (
          <Alert severity="success">
            Queued — UUID: <strong>{result.message_uuid}</strong>
          </Alert>
        )}
      </Stack>
    </Box>
  );
}

interface BatchRow {
  to: string;
  from: string;
  text: string;
}

function parseCsv(text: string): BatchRow[] {
  const lines = text.trim().split('\n');
  // Skip header row if it starts with "to" or "destination"
  const start = lines[0].toLowerCase().startsWith('to') ? 1 : 0;
  return lines.slice(start).flatMap((line) => {
    const cols = line.split(',').map((c) => c.trim().replace(/^"|"$/g, ''));
    if (cols.length < 3) return [];
    return [{ to: cols[0], from: cols[1], text: cols[2] }];
  });
}

function BatchTab() {
  const [rows, setRows] = useState<BatchRow[]>([]);
  const [parseError, setParseError] = useState('');
  const [results, setResults] = useState<SendResult[]>([]);

  const mutation = useMutation({
    mutationFn: sendBatch,
    onSuccess: (data) => setResults(data.results),
  });

  const onFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setParseError('');
    setResults([]);
    const reader = new FileReader();
    reader.onload = (ev) => {
      try {
        const parsed = parseCsv(ev.target?.result as string);
        if (parsed.length === 0) throw new Error('No valid rows found');
        setRows(parsed);
      } catch (err) {
        setParseError((err as Error).message);
        setRows([]);
      }
    };
    reader.readAsText(file);
  };

  return (
    <Box mt={2}>
      <Typography variant="body2" color="text.secondary" mb={2}>
        Upload a CSV with columns: <code>to, from, text</code>. First row may be a header.
      </Typography>

      <Button variant="outlined" component="label" startIcon={<UploadFileIcon />}>
        Choose CSV file
        <input type="file" hidden accept=".csv,text/csv" onChange={onFileChange} />
      </Button>

      {parseError && <Alert severity="error" sx={{ mt: 2 }}>{parseError}</Alert>}

      {rows.length > 0 && (
        <Box mt={2}>
          <Typography variant="body2" mb={1}>
            {rows.length} messages ready to send
          </Typography>
          <Box
            sx={{
              maxHeight: 200,
              overflow: 'auto',
              border: '1px solid',
              borderColor: 'divider',
              borderRadius: 1,
              p: 1,
              mb: 2,
              fontFamily: 'monospace',
              fontSize: 12,
            }}
          >
            {rows.slice(0, 5).map((r, i) => (
              <Box key={i}>{`${r.to} | ${r.from} | ${r.text.slice(0, 40)}…`}</Box>
            ))}
            {rows.length > 5 && (
              <Box color="text.secondary">…and {rows.length - 5} more</Box>
            )}
          </Box>

          <Button
            variant="contained"
            startIcon={mutation.isPending ? <CircularProgress size={16} color="inherit" /> : <SendIcon />}
            disabled={mutation.isPending}
            onClick={() => mutation.mutate(rows)}
          >
            {mutation.isPending ? 'Sending…' : `Send ${rows.length} Messages`}
          </Button>
        </Box>
      )}

      {mutation.isError && (
        <Alert severity="error" sx={{ mt: 2 }}>{(mutation.error as Error).message}</Alert>
      )}

      {results.length > 0 && (
        <Alert severity="success" sx={{ mt: 2 }}>
          {results.length} messages queued.{' '}
          <Chip
            label={`${results.length} queued`}
            size="small"
            color="success"
            sx={{ ml: 1 }}
          />
        </Alert>
      )}
    </Box>
  );
}

export default function SendMessagePage() {
  const [tab, setTab] = useState(0);

  return (
    <Box>
      <Typography variant="h5" fontWeight={600} mb={3}>
        Send Message
      </Typography>

      <Card variant="outlined" sx={{ maxWidth: 620 }}>
        <CardContent>
          <Tabs value={tab} onChange={(_, v) => setTab(v)} sx={{ mb: 1 }}>
            <Tab label="Single" />
            <Tab label="Batch (CSV)" />
          </Tabs>
          <Divider />
          {tab === 0 ? <SingleTab /> : <BatchTab />}
        </CardContent>
      </Card>
    </Box>
  );
}
