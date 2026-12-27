# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.331'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.331/aviary_v1.0.331_darwin_arm64.tar.gz'
      sha256 '31fbe94f8e09c0ad6d83292a705dbe73612c9fe424490bf4494d32b3cc718037'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.331/aviary_v1.0.331_darwin_amd64.tar.gz'
      sha256 '1f10cc0fa41a14663fef5b93877110322bf045db65259d1c306004afd79a0e16'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.331/aviary_v1.0.331_linux_arm64.tar.gz'
      sha256 '6ffae94d4e9bb8eec6e54282619d53236a13ec71a97423887188a2cbb90ee316'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.331/aviary_v1.0.331_linux_amd64.tar.gz'
      sha256 '7b8a9382ac99574dafe69abae94853c3f291b46ee3779a275eb9506e428d9078'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
