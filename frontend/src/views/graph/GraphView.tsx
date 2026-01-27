import React, { useState, useEffect, useCallback, useMemo } from 'react';
import {
  Box,
  Paper,
  Typography,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  CircularProgress,
  Button,
  Grid,
  Card,
  CardContent,
} from '@mui/material';
import {
  BarChart,
  Bar,
  LineChart,
  Line,
  PieChart,
  Pie,
  Cell,
  AreaChart,
  Area,
  RadarChart,
  Radar,
  PolarGrid,
  PolarAngleAxis,
  PolarRadiusAxis,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
} from 'recharts';
import apiClient from '../../services/api';
import { locale } from '../../i18n/locale';

interface GraphViewProps {
  model: string;
  viewId?: number;
  domain?: any[];
  context?: { [key: string]: any };
}

type ChartType = 'line' | 'bar' | 'pie' | 'donut' | 'area' | 'radar';

const COLORS = ['#0088FE', '#00C49F', '#FFBB28', '#FF8042', '#8884d8', '#82ca9d', '#ffc658'];

const GraphView: React.FC<GraphViewProps> = ({ model, domain = [], context = {} }) => {
  const [chartType, setChartType] = useState<ChartType>(context.chart_type || 'bar');
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [xField, setXField] = useState<string>(context.x_field || 'name');
  const [yField, setYField] = useState<string>(context.y_field || 'id');
  const [_groupBy, _setGroupBy] = useState<string>(context.group_by || '');

  // Memoize domain for stable dependency
  const domainKey = useMemo(() => JSON.stringify(domain), [domain]);

  // Load data
  const loadData = useCallback(async () => {
    try {
      setLoading(true);
      setError(null);

      const response = await apiClient.searchRead<any>(model, {
        domain: domain,
        fields: ['id', xField, yField, _groupBy].filter(Boolean),
        limit: 1000,
      });

      // Process data for charts
      let processedData: any[] = [];

      if (_groupBy) {
        // Group data by field
        const grouped: { [key: string]: any } = {};
        response.records.forEach((record: any) => {
          const key = record[_groupBy] || 'Unknown';
          if (!grouped[key]) {
            grouped[key] = { [xField]: key, [yField]: 0, count: 0 };
          }
          grouped[key][yField] += Number(record[yField]) || 1;
          grouped[key].count += 1;
        });
        processedData = Object.values(grouped);
      } else {
        // Use records directly
        processedData = response.records.map((record: any) => ({
          [xField]: record[xField] || `#${record.id}`,
          [yField]: Number(record[yField]) || 1,
        }));
      }

      setData(processedData);
    } catch (err: any) {
      setError(err?.message || 'Failed to load data');
      console.error('Failed to load graph data:', err);
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [model, domainKey, xField, yField, _groupBy]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  // Get available fields (simplified - in real app, fetch from model definition)
  const availableFields = [
    { value: 'id', label: 'ID' },
    { value: 'name', label: 'Name' },
    { value: 'created_at', label: 'Created At' },
    { value: 'updated_at', label: 'Updated At' },
  ];

  // Render chart based on type
  const renderChart = () => {
    if (data.length === 0) {
      return (
        <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
          <Typography variant="body2" color="text.secondary">
            No data to display
          </Typography>
        </Box>
      );
    }

    // Wrap charts in a container with explicit dimensions to prevent ResponsiveContainer warnings
    // Use a div with explicit styles to ensure ResponsiveContainer can measure parent dimensions
    const chartWrapperStyle: React.CSSProperties = {
      width: '100%',
      height: '400px',
      minHeight: '400px',
      position: 'relative',
    };

    switch (chartType) {
      case 'line':
        return (
          <div style={chartWrapperStyle}>
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={data}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis dataKey={xField} />
                <YAxis />
                <Tooltip />
                <Legend />
                <Line type="monotone" dataKey={yField} stroke="#8884d8" strokeWidth={2} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        );

      case 'bar':
        return (
          <div style={chartWrapperStyle}>
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={data}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis dataKey={xField} />
                <YAxis />
                <Tooltip />
                <Legend />
                <Bar dataKey={yField} fill="#8884d8" />
              </BarChart>
            </ResponsiveContainer>
          </div>
        );

      case 'pie':
        return (
          <div style={chartWrapperStyle}>
            <ResponsiveContainer width="100%" height="100%">
              <PieChart>
                <Pie
                  data={data}
                  cx="50%"
                  cy="50%"
                  labelLine={false}
                  label={(props: any) => `${props[xField]}: ${props[yField]}`}
                  outerRadius={120}
                  fill="#8884d8"
                  dataKey={yField}
                  nameKey={xField}
                >
                  {data.map((_, index) => (
                    <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />
                  ))}
                </Pie>
                <Tooltip />
                <Legend />
              </PieChart>
            </ResponsiveContainer>
          </div>
        );

      case 'donut':
        return (
          <div style={chartWrapperStyle}>
            <ResponsiveContainer width="100%" height="100%">
              <PieChart>
                <Pie
                  data={data}
                  cx="50%"
                  cy="50%"
                  labelLine={false}
                  label={(props: any) => `${props[xField]}: ${props[yField]}`}
                  innerRadius={60}
                  outerRadius={120}
                  fill="#8884d8"
                  dataKey={yField}
                  nameKey={xField}
                >
                  {data.map((_, index) => (
                    <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />
                  ))}
                </Pie>
                <Tooltip />
                <Legend />
              </PieChart>
            </ResponsiveContainer>
          </div>
        );

      case 'area':
        return (
          <div style={chartWrapperStyle}>
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={data}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis dataKey={xField} />
                <YAxis />
                <Tooltip />
                <Legend />
                <Area
                  type="monotone"
                  dataKey={yField}
                  stroke="#8884d8"
                  fill="#8884d8"
                  fillOpacity={0.3}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        );

      case 'radar':
        return (
          <div style={chartWrapperStyle}>
            <ResponsiveContainer width="100%" height="100%">
              <RadarChart cx="50%" cy="50%" outerRadius="80%" data={data}>
                <PolarGrid />
                <PolarAngleAxis dataKey={xField} />
                <PolarRadiusAxis />
                <Radar
                  name={yField}
                  dataKey={yField}
                  stroke="#8884d8"
                  fill="#8884d8"
                  fillOpacity={0.6}
                />
                <Legend />
                <Tooltip />
              </RadarChart>
            </ResponsiveContainer>
          </div>
        );

      default:
        return null;
    }
  };

  if (loading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    );
  }

  if (error) {
    return (
      <Paper sx={{ p: 3 }}>
        <Typography color="error">{error}</Typography>
        <Button onClick={loadData} sx={{ mt: 2 }}>
          Retry
        </Button>
      </Paper>
    );
  }

  return (
    <Box sx={{ p: 2 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h5">Graph View</Typography>
      </Box>

      {/* Controls */}
      <Paper sx={{ p: 2, mb: 2 }}>
        <Grid container spacing={2}>
          <Grid item xs={12} sm={4}>
            <FormControl fullWidth>
              <InputLabel>Chart Type</InputLabel>
              <Select
                value={chartType}
                label="Chart Type"
                onChange={(e) => setChartType(e.target.value as ChartType)}
              >
                <MenuItem value="line">Line Chart</MenuItem>
                <MenuItem value="bar">Bar Chart</MenuItem>
                <MenuItem value="area">Area Chart</MenuItem>
                <MenuItem value="pie">Pie Chart</MenuItem>
                <MenuItem value="donut">Donut Chart</MenuItem>
                <MenuItem value="radar">Radar Chart</MenuItem>
              </Select>
            </FormControl>
          </Grid>
          <Grid item xs={12} sm={4}>
            <FormControl fullWidth>
              <InputLabel>X Axis</InputLabel>
              <Select
                value={xField}
                label="X Axis"
                onChange={(e) => setXField(e.target.value)}
              >
                {availableFields.map(field => (
                  <MenuItem key={field.value} value={field.value}>
                    {field.label}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
          <Grid item xs={12} sm={4}>
            <FormControl fullWidth>
              <InputLabel>Y Axis</InputLabel>
              <Select
                value={yField}
                label="Y Axis"
                onChange={(e) => setYField(e.target.value)}
              >
                {availableFields.map(field => (
                  <MenuItem key={field.value} value={field.value}>
                    {field.label}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
        </Grid>
      </Paper>

      {/* Chart */}
      <Paper sx={{ p: 2 }}>
        {renderChart()}
      </Paper>

      {/* Summary Stats */}
      {data.length > 0 && (
        <Grid container spacing={2} sx={{ mt: 2 }}>
          <Grid item xs={12} sm={4}>
            <Card>
              <CardContent>
                <Typography variant="h6">Total Records</Typography>
                <Typography variant="h4">{data.length}</Typography>
              </CardContent>
            </Card>
          </Grid>
          <Grid item xs={12} sm={4}>
            <Card>
              <CardContent>
                <Typography variant="h6">Total Value</Typography>
                <Typography variant="h4">
                  {data.reduce((sum, item) => sum + (Number(item[yField]) || 0), 0)}
                </Typography>
              </CardContent>
            </Card>
          </Grid>
          <Grid item xs={12} sm={4}>
            <Card>
              <CardContent>
                <Typography variant="h6">Average Value</Typography>
                <Typography variant="h4">
                  {data.length > 0
                    ? locale.formatNumber(
                        data.reduce((sum, item) => sum + (Number(item[yField]) || 0), 0) / data.length,
                        { minimumFractionDigits: 2, maximumFractionDigits: 2 }
                      )
                    : 0}
                </Typography>
              </CardContent>
            </Card>
          </Grid>
        </Grid>
      )}
    </Box>
  );
};

export default GraphView;
