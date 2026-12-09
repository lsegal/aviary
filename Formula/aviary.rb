# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.136'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.136/aviary_v1.0.136_darwin_arm64.tar.gz'
      sha256 'ebb7d8ffae209db4f94a34fe44d3d3ef4b41d43309cd2b4b83bef90cde18c1c4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.136/aviary_v1.0.136_darwin_amd64.tar.gz'
      sha256 'dc6dc367a31f0074fc9c4223ed68da09976c72d653e2b7f82f154cc81ac3801d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.136/aviary_v1.0.136_linux_arm64.tar.gz'
      sha256 '824ba52a86ac94d33ed25b0f049710a1142a10a431edcc3d45b169c7930ba07d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.136/aviary_v1.0.136_linux_amd64.tar.gz'
      sha256 'a78b71d2b34531a4006715b5ba2c051782a521fe0c2e781e65b2bf270aa37b6d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
