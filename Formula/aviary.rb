# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.289'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.289/aviary_v1.0.289_darwin_arm64.tar.gz'
      sha256 '2f1e05269d2973a0a5df53aa4de43a1c5a5a765ed91b6d9c3aded88bec98dd7e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.289/aviary_v1.0.289_darwin_amd64.tar.gz'
      sha256 '3eeb5e539d096bea25f7584da8bd47c74072843ddf07987f55af1b62dd7f5203'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.289/aviary_v1.0.289_linux_arm64.tar.gz'
      sha256 '8dc471f4667c0a02dd6556c1ddea168df4a420998a227cb531119efa5e08e190'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.289/aviary_v1.0.289_linux_amd64.tar.gz'
      sha256 'e2eacd6ba0a5bb24d974e9c229df09dd3ddd5e338eec3ba15df117fa8d3dfaf0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
