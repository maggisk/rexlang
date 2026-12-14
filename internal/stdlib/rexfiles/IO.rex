import Std:Result (Result)

-- | Write a value as text, without ending the line. The text is that of show, and the result
-- is the value. The console of a browser only shows whole lines. There the text waits until its line ends, or until the
-- program has nothing to do.
--
--     print 1    -- writes 1
--
export
print : Show a => a -> a
print x =
    let _ = write (show x)
    in x


-- | The same, and end the line.
--
--     println [1, 2]    -- writes [1, 2] and a line break
--
export
println : Show a => a -> a
println x =
    let _ = writeLine (show x)
    in x


external write : String -> ()

external writeLine : String -> ()


-- A browser does not have any of the functions below. A program for one that can reach them does not compile.


export external readLine : String -> String

export external readFile : String -> Result String String

export external writeFile : String -> String -> Result () String

export external appendFile : String -> String -> Result () String

export external fileExists : String -> Bool

export external listDir : String -> Result [String] String
