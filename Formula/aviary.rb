# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.371'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.371/aviary_v1.0.371_darwin_arm64.tar.gz'
      sha256 'fda390ffaa4cedcc371894441664278d371528e0a3662aa102f2fd1df754c23c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.371/aviary_v1.0.371_darwin_amd64.tar.gz'
      sha256 '60224594b1fdd3fa9b3dafd505feedc7f0f2ea319859eda985b6ca9db3c6cf63'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.371/aviary_v1.0.371_linux_arm64.tar.gz'
      sha256 'db15e515d74de4032ceadf53aa3d4ce60c7f2a53e29ab8e62618b0612aab0215'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.371/aviary_v1.0.371_linux_amd64.tar.gz'
      sha256 'b2d2fd102ac93036b299b7ddf3636414f6939931ea1531a0f95eea7815dd34fd'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
