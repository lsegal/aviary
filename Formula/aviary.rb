# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.126'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.126/aviary_v1.0.126_darwin_arm64.tar.gz'
      sha256 'b2b724fd7b2b815620bc6c288ee10951d80496a72a788b85a228a725e11965fa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.126/aviary_v1.0.126_darwin_amd64.tar.gz'
      sha256 '5a7fb2e62d08d96a355a3b84758f963afbea363d3e62d5249e96395a56aa510c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.126/aviary_v1.0.126_linux_arm64.tar.gz'
      sha256 '7c125bc2a398d4a6e19a0298352b6cb4ebf09bd3668d628239ba2148b76435b0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.126/aviary_v1.0.126_linux_amd64.tar.gz'
      sha256 'd61cf9a390ff91fa7f9a8ea66105a0d3d939f09d088d5d333c16b7b39bf95499'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
