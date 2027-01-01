# Cookbook: Expense Tracker

Add expenses with a category, list them, total them; saved to
`expenses.json` between runs. Source: `examples/expense/`.

## Folder structure

```text
examples/expense/
  tricks.info
  main.trx
  expenses.json   (created on first exit)
```

## Complete source

```tricks
-- Expense tracker: add expenses with a category, see the list
-- and the total. Saved to expenses.json between runs.
use files
use json

a Expense has
    Title text
    Category text
    Amount number

expenses = [] of Expense
if file "expenses.json" exists
    saved = read file "expenses.json" or else ""
    expenses = read json saved as list of Expense or else expenses

running = yes
while running
    say ""
    say "EXPENSE TRACKER"
    say "1. Add expense"
    say "2. List expenses"
    say "3. Total spent"
    say "4. Exit"
    choice = ask "Choose an option: "
    if choice = "1"
        title = ask "Title: "
        category = ask "Category: "
        amount = number from ask "Amount: Rs. " or else 0
        if amount > 0
            add Expense Title title, Category category, Amount amount to expenses
            say "Added [title]."
        else
            say "Please enter a valid amount."
    else if choice = "2"
        if expenses.length = 0
            say "No expenses yet."
        for expense in expenses
            say "- [expense.Title] ([expense.Category]): Rs. [expense.Amount]"
    else if choice = "3"
        total = 0
        for expense in expenses
            add expense.Amount to total
        say "Total spent: Rs. [total]"
    else if choice = "4"
        running = no
    else
        say "Invalid option, try again."

try
    data = turn expenses into json
    write data to file "expenses.json"
    say "Saved [expenses.length] expenses."
catch problem
    say "Could not save: [problem]"
```

## Constructs used

- Menu loop pattern (`while` + `ask` + `if` chain), same as banking.
- `a Expense has` group; `expenses = [] of Expense`;
  `add Expense Title title, Category category, Amount amount to expenses`.
- Totals: accumulate in a `for expense in expenses` loop with
  `add expense.Amount to total`.
- Persistence: load with `read json saved as list of Expense or else
  expenses`, save with `turn expenses into json` +
  `write data to file "expenses.json"` inside `try`/`catch`.

## Run it

```text
tricks run examples/expense
```

## Verified output

Input: add Groceries/Food/2500, add Bus pass/Transport/500, list,
total, exit; then a second run asking for the total.

```text
EXPENSE TRACKER
1. Add expense
2. List expenses
3. Total spent
4. Exit
Choose an option: Title: Category: Amount: Rs. Added Groceries.
...
- Groceries (Food): Rs. 2500
- Bus pass (Transport): Rs. 500
...
Total spent: Rs. 3000
...
Saved 2 expenses.
--- second run ---
Total spent: Rs. 3000
```

## Tests

```text
tricks check examples/expense
printf '1\nGroceries\nFood\n2500\n3\n4\n' | tricks run examples/expense/main.trx
```

## Common mistakes

- Amount as text: convert with `number from ask "..." or else 0`
  and validate `amount > 0`.
- Forgetting the `file ... exists` guard before first load.
- Category totals/reports need a map loop
  (`for category, amount in totals`); there is no group-by helper.
