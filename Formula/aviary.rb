# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.141'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.141/aviary_v1.0.141_darwin_arm64.tar.gz'
      sha256 '65e2d4720cacce41c1aa67751e77d4d183853f04b67f38533562352153d4941e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.141/aviary_v1.0.141_darwin_amd64.tar.gz'
      sha256 '661f673df84177e82c4d6a3e73dcb1e495e825b68066cceb6d52d0a6241cd6fd'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.141/aviary_v1.0.141_linux_arm64.tar.gz'
      sha256 'e39e482fa00e68f2edebae5f2d0f35c4b88e6fed7151eb30b0a322b1e8e0c051'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.141/aviary_v1.0.141_linux_amd64.tar.gz'
      sha256 '38be09b19536c9043790a5266b03b1b7f8657550a0dd8dd219d5f4cda87fa185'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
