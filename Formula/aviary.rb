# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.75'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.75/aviary_v1.0.75_darwin_arm64.tar.gz'
      sha256 '696733632999477c27ae49ca2178bd028bae94006a143e066dfc3323b72c591e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.75/aviary_v1.0.75_darwin_amd64.tar.gz'
      sha256 '6dd9268cfe2e21f032efc1d804b5bbac72dbff3456bcce1208d2294704768965'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.75/aviary_v1.0.75_linux_arm64.tar.gz'
      sha256 'edd24ba0c35d111e27619d74a50382b9197eb744287a7254a1e66046afbc1067'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.75/aviary_v1.0.75_linux_amd64.tar.gz'
      sha256 'e30a3f58c9016ff9c346c8e83dbf27394505885661ffb58744bcc708fb445b59'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
