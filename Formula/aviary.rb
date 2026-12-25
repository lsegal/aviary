# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.305'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.305/aviary_v1.0.305_darwin_arm64.tar.gz'
      sha256 '3c182cddc6eee7fcd916f2f7e239e81b4458ac14dde0f89d445b441418c056cf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.305/aviary_v1.0.305_darwin_amd64.tar.gz'
      sha256 '29c806dc71eac62ca22ac3a80d3aa98b172e36e7ec7d3999e59e829e27ebdb07'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.305/aviary_v1.0.305_linux_arm64.tar.gz'
      sha256 '9b0a1a3c977be11cd0ae9a6ed55e733e7d8752fb87ee4966b3d27c53c75fb74e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.305/aviary_v1.0.305_linux_amd64.tar.gz'
      sha256 'f6b61de97325636144c2ac7926af3864e827c4fed561b595da09ecd0fb58aeac'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
