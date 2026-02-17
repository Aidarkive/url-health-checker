import csv
from collections import Counter

# Configuration
input_file = 'scan_results.csv'

def main():
    status_counts = Counter()
    issue_counts = Counter()
    total = 0
    healthy = 0
    
    print(f"📊 Analyzing {input_file}...\n")
    
    try:
        with open(input_file, 'r', encoding='utf-8') as f:
            reader = csv.DictReader(f)
            for row in reader:
                total += 1
                status = row['Status']
                status_counts[status] += 1
                
                if row['Healthy'] == 'true':
                    healthy += 1
                
                # Split issues by semicolon if multiple exist
                if row['Issues']:
                    for issue in row['Issues'].split(';'):
                        issue_counts[issue.strip()] += 1

    except FileNotFoundError:
        print("❌ Error: scan_results.csv not found!")
        return

    # --- REPORT ---
    print(f"Total URLs Scanned: {total:,}")
    print(f"✅ Success Rate:     {healthy/total:.1%}")
    print("-" * 30)
    
    print("\n🔍 Status Code Breakdown:")
    for code, count in status_counts.most_common(5):
        print(f"   {code}: {count:,}  ({count/total:.1%})")
        
    print("\n⚠️  Top Issues Found:")
    for issue, count in issue_counts.most_common(5):
        print(f"   {issue}: {count:,}")

if __name__ == "__main__":
    main()