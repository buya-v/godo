import React, { useCallback, useEffect, useState } from 'react';
import { Alert, Button, Paper, Stack } from '@mui/material';
import apiClient, { WorkflowTransition } from '../services/api';

interface WorkflowButtonsProps {
  model: string;
  recordId: number;
  // Called after a transition commits, so the page can reload the record whose
  // fields the transition just changed.
  onTransition?: () => void;
}

// WorkflowButtons renders one button per transition available from a saved
// record's current state (backend/internal/api/rest/router_workflow.go) and
// executes the clicked one. A model with no workflow, or a state with no
// transition out of it, renders nothing at all; a failed execution is shown
// rather than swallowed, because the server rolls the whole transition back.
const WorkflowButtons: React.FC<WorkflowButtonsProps> = ({ model, recordId, onTransition }) => {
  const [transitions, setTransitions] = useState<WorkflowTransition[]>([]);
  const [executing, setExecuting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadTransitions = useCallback(async () => {
    try {
      const response = await apiClient.getAvailableTransitions(model, recordId);
      setTransitions(response.transitions ?? []);
    } catch {
      // The endpoint answers with an empty list when there is no workflow; a
      // request failure is equally nothing the user can act on, so the control
      // stays hidden instead of showing an error the user cannot resolve.
      setTransitions([]);
    }
  }, [model, recordId]);

  useEffect(() => {
    void loadTransitions();
  }, [loadTransitions]);

  const handleExecute = async (transition: WorkflowTransition) => {
    setExecuting(true);
    setError(null);
    try {
      await apiClient.executeTransition(model, recordId, transition.to_state);
      await loadTransitions();
      onTransition?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Workflow transition failed');
    } finally {
      setExecuting(false);
    }
  };

  if (transitions.length === 0) {
    return null;
  }

  return (
    <Paper sx={{ p: 2, mb: 2 }} data-testid="workflow-buttons">
      {error && (
        <Alert severity="error" sx={{ mb: 1 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
        {transitions.map((transition) => (
          <Button
            key={transition.id}
            variant="outlined"
            data-testid="workflow-transition-button"
            disabled={executing}
            onClick={() => void handleExecute(transition)}
          >
            {transition.name}
          </Button>
        ))}
      </Stack>
    </Paper>
  );
};

export default WorkflowButtons;
