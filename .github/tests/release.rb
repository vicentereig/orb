# Exercise the release scripts in an isolated directory with a fake gh executable.
require "base64"
require "digest"
require "open3"
require "tmpdir"
require "yaml"

jobs = YAML.load_file(File.join(__dir__, "../workflows/release.yml")).fetch("jobs")
bundle = jobs.fetch("publish").fetch("steps").find { |step| step["id"] == "bundle" }.fetch("run")
render, publish = jobs.fetch("update-homebrew").fetch("steps").map { |step| step.fetch("run") }

Dir.mktmpdir do |dir|
  Dir.chdir(dir) do
    File.write("gh", <<~'SH')
      #!/bin/bash
      set -eu
      case "$1 $2" in
        "release download") cp release-files/checksums.txt checksums.txt ;;
        "api repos/vicentereig/homebrew-tap/contents/Formula/orb.rb") cat tap-sha ;;
        "api --method")
          test "$3" = PUT
          test "$4" = repos/vicentereig/homebrew-tap/contents/Formula/orb.rb
          test "$6" = "sha=$(cat tap-sha)"
          test "$8" = "message=Update orb to $GITHUB_REF_NAME"
          printf '%s' "${10}" > payload
          ;;
        *) exit 1 ;;
      esac
    SH
    File.chmod(0755, "gh")
    env = {"PATH"=>"#{dir}:#{ENV.fetch("PATH")}", "GITHUB_OUTPUT"=>"#{dir}/output",
           "GITHUB_REPOSITORY"=>"vicentereig/orb", "GITHUB_REF_NAME"=>"v1.2.3", "GH_TOKEN"=>"synthetic"}
    run = lambda do |script, success = true|
      log, status = Open3.capture2e(env, "bash", "-c", script, unsetenv_others: true)
      abort "Unexpected workflow status #{status}\n#{log}" unless status.success? == success
    end
    Dir.mkdir("release")
    names = %w[windows-amd64.zip linux-arm64.tar.gz linux-amd64.tar.gz darwin-arm64.tar.gz darwin-amd64.tar.gz]
    names.each do |name|
      file = "orb-#{name}"
      File.write("release/#{file}", name)
      File.write("release/#{file}.sha256", "#{Digest::SHA256.hexdigest(name)}  #{file}\n")
    end
    run.call(bundle)
    env["MANIFEST_SHA"] = File.read("output").strip.split("=").last
    run.call(render)
    formula = File.read("orb.rb")
    abort "Bad formula" unless formula.include?('version "1.2.3"') && formula.scan(/sha256 "[0-9a-f]{64}"/).length == 4
    File.write("tap-sha", "a" * 40)
    run.call(publish)
    abort "Bad update" unless File.read("payload") == "content=#{Base64.strict_encode64(formula)}"
    File.delete("payload")
    File.write("tap-sha", Digest::SHA1.hexdigest("blob #{formula.bytesize}\0#{formula}"))
    run.call(publish)
    abort "Unexpected duplicate update" if File.exist?("payload")
    env["GH_TOKEN"] = ""
    run.call(publish, false)
    File.open("release-files/checksums.txt", "a") { |f| f.puts "tampered" }
    run.call(render, false)
    puts "Release workflow checks passed"
  end
end
