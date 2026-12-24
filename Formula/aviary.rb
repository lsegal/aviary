# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.287'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.287/aviary_v1.0.287_darwin_arm64.tar.gz'
      sha256 '9ab364597446db0a8cf583b688a4b63a29f318dbf6a896b2cd4a1b2ee4352bd4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.287/aviary_v1.0.287_darwin_amd64.tar.gz'
      sha256 '1dc755630a14baf7737202a5fbb782b6bea854382b1e5e9a97c302e663944230'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.287/aviary_v1.0.287_linux_arm64.tar.gz'
      sha256 '01de6196672f1f5d16319e27986450d36bd230cacfd3f560bcb0c56572b6aa79'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.287/aviary_v1.0.287_linux_amd64.tar.gz'
      sha256 'e719ebb07dcf1bfaf833351baa4d7733416307a12f64cdeb52b8f14caae24111'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
