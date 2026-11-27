
import subprocess
from pathlib import Path

REPO_IDENTIFIER = "freedomzegreat/addis-eats-api"

IGNORE_DIRS = {
    ".git",
    "node_modules",
    "__pycache__",
    ".venv",
    "venv",
    "env",
    "dist",
    "build",
    ".next",
    ".cache",
    "coverage",
}

SENSITIVE_FILES = {
    ".env",
    "id_rsa",
    "id_ed25519",
}


def git(repo, *args):
    return subprocess.run(
        ["git", *args],
        cwd=repo,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace"
    )


def get_repository():
    # Detect the Git root from the VS Code terminal directory
    result = subprocess.run(
        ["git", "rev-parse", "--show-toplevel"],
        capture_output=True,
        text=True
    )

    if result.returncode != 0:
        raise RuntimeError(
            "Open the repository folder in VS Code and run this script "
            "from its integrated terminal."
        )

    repo = Path(result.stdout.strip()).resolve()

    remote = git(str(repo), "remote", "get-url", "origin")

    if remote.returncode != 0:
        raise RuntimeError("GitHub origin remote not found.")

    remote_url = remote.stdout.strip().lower().removesuffix(".git")

    if REPO_IDENTIFIER not in remote_url:
        raise RuntimeError("This is not the addis-eats-api repository.")

    branch = git(str(repo), "branch", "--show-current")

    if branch.returncode != 0 or not branch.stdout.strip():
        raise RuntimeError("Cannot determine current branch.")

    return str(repo), branch.stdout.strip()


def get_changed_files(repo):
    result = git(
        repo,
        "status",
        "--porcelain=v1",
        "-z",
        "--untracked-files=all",
        "--no-renames"
    )

    if result.returncode != 0:
        raise RuntimeError(result.stderr)

    files = []

    for entry in result.stdout.split("\0"):
        if not entry:
            continue

        status = entry[:2]
        filename = entry[3:]

        if not filename:
            continue

        if "U" in status or status in {"AA", "DD"}:
            raise RuntimeError(
                f"Unresolved merge conflict: {filename}"
            )

        parts = filename.replace("\\", "/").split("/")
        basename = parts[-1]

        if any(part in IGNORE_DIRS for part in parts):
            continue

        if basename in SENSITIVE_FILES:
            continue

        if basename.startswith(".env.") and basename != ".env.example":
            continue

        files.append(filename)

    return sorted(set(files))


def auto_commit():
    try:
        repo, branch = get_repository()

        print("\nRepository:", repo)
        print("Branch:", branch)

        # Do not mix existing staged changes
        staged = git(repo, "diff", "--cached", "--quiet")

        if staged.returncode == 1:
            print("Existing staged changes detected.")
            print("Please commit or unstage them first.")
            return

        if staged.returncode != 0:
            raise RuntimeError("Unable to inspect staging area.")

        files = get_changed_files(repo)

        if not files:
            print("No changed files found.")
            return

        print(f"\nFound {len(files)} changed files.\n")

        successful = 0

        for index, filename in enumerate(files, 1):
            message = Path(filename).name

            print(f"[{index}/{len(files)}] Processing {filename}")

            # Stage one file
            result = git(repo, "add", "-A", "--", filename)

            if result.returncode != 0:
                print("Staging failed:", result.stderr)
                return

            staged = git(repo, "diff", "--cached", "--quiet")

            if staged.returncode == 0:
                print("No changes to commit. Skipping.")
                continue

            if staged.returncode != 1:
                print("Cannot inspect staged changes.")
                return

            # Commit with filename only
            result = git(repo, "commit", "-m", message)

            if result.returncode != 0:
                print("Commit failed:", result.stderr)
                return

            print("Committed:", message)

            # Push immediately
            result = git(repo, "push", "origin", branch)

            if result.returncode != 0:
                print("Push failed:", result.stderr)
                print("Stopping automation.")
                return

            successful += 1
            print("Pushed successfully!\n")

        print("=" * 40)
        print("AUTOMATION COMPLETED")
        print("Successful commits:", successful)
        print("=" * 40)

    except (RuntimeError, OSError) as error:
        print("\nERROR:", error)


if __name__ == "__main__":
    auto_commit()
