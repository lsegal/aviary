# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.171'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.171/aviary_v1.0.171_darwin_arm64.tar.gz'
      sha256 '4c185fc4558eec6198faaa87e2191baa1742fdc2c3fa940738951d933908562f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.171/aviary_v1.0.171_darwin_amd64.tar.gz'
      sha256 '88ac7da9374f9e02f1da56ace2637a8b4fe01f27b3f78aa814ed826145655c83'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.171/aviary_v1.0.171_linux_arm64.tar.gz'
      sha256 'bade8b5fe20a370b0710e75f4a803c33817f70d53a61ce3b5257036644c0d8a2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.171/aviary_v1.0.171_linux_amd64.tar.gz'
      sha256 'ab5c8d5087993f4438df629a2977900e8ed3bd42a947c8a33173d7445d271373'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
