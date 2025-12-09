#!/usr/bin/env python3
"""
AI Agent Task Executor
Manages and executes tasks for the godo project
"""

import json
import os
import sys
from datetime import datetime
from pathlib import Path
from typing import Dict, List, Optional
import subprocess

class TaskManager:
    def __init__(self, task_file: str = "task_manager.json"):
        self.task_file = Path(task_file)
        self.tasks = self.load_tasks()
        
    def load_tasks(self) -> Dict:
        """Load tasks from JSON file"""
        if self.task_file.exists():
            with open(self.task_file, 'r') as f:
                return json.load(f)
        return {
            "project": "godo",
            "version": "1.0.0",
            "status": "planning",
            "phases": [],
            "agents": [],
            "dependencies": {},
            "completed_tasks": [],
            "in_progress_tasks": [],
            "blocked_tasks": []
        }
    
    def save_tasks(self):
        """Save tasks to JSON file"""
        with open(self.task_file, 'w') as f:
            json.dump(self.tasks, f, indent=2)
    
    def add_task(self, task_id: str, task_data: Dict):
        """Add a new task"""
        # Find the appropriate phase and add task
        for phase in self.tasks["phases"]:
            if task_data.get("phase_id") == phase["id"]:
                if "tasks" not in phase:
                    phase["tasks"] = []
                phase["tasks"].append({
                    "id": task_id,
                    **task_data,
                    "status": "pending",
                    "created_at": datetime.now().isoformat()
                })
                break
        self.save_tasks()
    
    def update_task_status(self, task_id: str, status: str):
        """Update task status"""
        for phase in self.tasks["phases"]:
            for task in phase.get("tasks", []):
                if task["id"] == task_id:
                    task["status"] = status
                    task["updated_at"] = datetime.now().isoformat()
                    
                    # Update tracking lists
                    if status == "completed":
                        if task_id not in self.tasks["completed_tasks"]:
                            self.tasks["completed_tasks"].append(task_id)
                        if task_id in self.tasks["in_progress_tasks"]:
                            self.tasks["in_progress_tasks"].remove(task_id)
                    elif status == "in_progress":
                        if task_id not in self.tasks["in_progress_tasks"]:
                            self.tasks["in_progress_tasks"].append(task_id)
                    
                    self.save_tasks()
                    return True
        return False
    
    def get_ready_tasks(self) -> List[Dict]:
        """Get tasks that are ready to execute (dependencies met)"""
        ready = []
        for phase in self.tasks["phases"]:
            for task in phase.get("tasks", []):
                if task["status"] == "pending":
                    # Check dependencies
                    deps = task.get("dependencies", [])
                    if all(dep in self.tasks["completed_tasks"] for dep in deps):
                        ready.append(task)
        return ready
    
    def assign_agent(self, task_id: str, agent_id: str):
        """Assign an agent to a task"""
        for phase in self.tasks["phases"]:
            for task in phase.get("tasks", []):
                if task["id"] == task_id:
                    task["assigned_agent"] = agent_id
                    task["assigned_at"] = datetime.now().isoformat()
                    self.save_tasks()
                    return True
        return False
    
    def get_task_report(self) -> str:
        """Generate a task status report"""
        total = 0
        completed = 0
        in_progress = 0
        pending = 0
        
        for phase in self.tasks["phases"]:
            for task in phase.get("tasks", []):
                total += 1
                if task["status"] == "completed":
                    completed += 1
                elif task["status"] == "in_progress":
                    in_progress += 1
                else:
                    pending += 1
        
        return f"""
Task Status Report
==================
Total Tasks: {total}
Completed: {completed} ({completed/total*100:.1f}%)
In Progress: {in_progress}
Pending: {pending}
        """


class AgentExecutor:
    """Executes tasks using AI agents"""
    
    def __init__(self, task_manager: TaskManager):
        self.task_manager = task_manager
        self.project_root = Path(__file__).parent.parent
        
    def execute_task(self, task: Dict) -> bool:
        """Execute a single task"""
        task_id = task["id"]
        task_type = task.get("type", "code")
        
        print(f"\n{'='*60}")
        print(f"Executing Task: {task_id}")
        print(f"Type: {task_type}")
        print(f"Description: {task.get('description', 'N/A')}")
        print(f"{'='*60}\n")
        
        # Update status
        self.task_manager.update_task_status(task_id, "in_progress")
        
        try:
            if task_type == "code":
                return self.execute_code_task(task)
            elif task_type == "test":
                return self.execute_test_task(task)
            elif task_type == "documentation":
                return self.execute_doc_task(task)
            else:
                print(f"Unknown task type: {task_type}")
                return False
        except Exception as e:
            print(f"Error executing task {task_id}: {e}")
            self.task_manager.update_task_status(task_id, "failed")
            return False
    
    def execute_code_task(self, task: Dict) -> bool:
        """Execute a code generation task"""
        # This would integrate with AI code generation
        # For now, create file structure
        file_path = self.project_root / task.get("file_path", "")
        if file_path:
            file_path.parent.mkdir(parents=True, exist_ok=True)
            # Create placeholder or use AI to generate code
            if not file_path.exists():
                file_path.write_text(f"// {task.get('description', 'Generated file')}\n")
            print(f"Created/Updated: {file_path}")
        return True
    
    def execute_test_task(self, task: Dict) -> bool:
        """Execute a test task"""
        # Run tests
        test_file = self.project_root / task.get("test_file", "")
        if test_file.exists():
            result = subprocess.run(["go", "test", str(test_file)], 
                                  capture_output=True, text=True)
            print(result.stdout)
            return result.returncode == 0
        return False
    
    def execute_doc_task(self, task: Dict) -> bool:
        """Execute a documentation task"""
        # Generate documentation
        doc_path = self.project_root / task.get("doc_path", "")
        if doc_path:
            doc_path.parent.mkdir(parents=True, exist_ok=True)
            doc_path.write_text(f"# {task.get('description', 'Documentation')}\n\n")
            print(f"Created documentation: {doc_path}")
        return True
    
    def run_ready_tasks(self, max_tasks: int = 5):
        """Execute ready tasks"""
        ready = self.task_manager.get_ready_tasks()
        executed = 0
        
        for task in ready[:max_tasks]:
            if self.execute_task(task):
                self.task_manager.update_task_status(task["id"], "completed")
                executed += 1
            else:
                self.task_manager.update_task_status(task["id"], "failed")
        
        return executed


def main():
    """Main execution"""
    manager = TaskManager("task_manager.json")
    executor = AgentExecutor(manager)
    
    if len(sys.argv) > 1:
        command = sys.argv[1]
        
        if command == "status":
            print(manager.get_task_report())
        elif command == "execute":
            max_tasks = int(sys.argv[2]) if len(sys.argv) > 2 else 5
            executed = executor.run_ready_tasks(max_tasks)
            print(f"\nExecuted {executed} tasks")
        elif command == "ready":
            ready = manager.get_ready_tasks()
            print(f"\nReady tasks: {len(ready)}")
            for task in ready:
                print(f"  - {task['id']}: {task.get('description', 'N/A')}")
    else:
        print("Usage: python agent_executor.py [status|execute|ready]")


if __name__ == "__main__":
    main()

